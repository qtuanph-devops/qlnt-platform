package identity_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
)

var testNow = time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)

type stubRepository struct {
	getByIDFn         func(context.Context, int64) (*identity.Account, error)
	getByNameFn       func(context.Context, string) (*identity.Account, error)
	getByEmailFn      func(context.Context, string) (*identity.Account, error)
	listFn            func(context.Context) ([]identity.Account, error)
	createFn          func(context.Context, identity.NewAccount) (*identity.Account, error)
	updateFn          func(context.Context, int64, identity.AccountUpdate) (*identity.Account, error)
	deleteFn          func(context.Context, int64) error
	setActivationFn   func(context.Context, int64, bool) error
	nameExistsFn      func(context.Context, string) (bool, error)
	emailExistsFn     func(context.Context, string) (bool, error)
	getResidentFn     func(context.Context, int64) (*identity.Resident, error)
	getResidentUserFn func(context.Context, int64) (*identity.Resident, error)
	listResidentsFn   func(context.Context, identity.ResidentFilter) ([]identity.ResidentWithUser, error)
	residentsByIDsFn  func(context.Context, []int64) ([]identity.Resident, error)
	ensureAdminFn     func(context.Context, identity.NewAccount) (bool, error)
}

func (s *stubRepository) GetAccountByID(ctx context.Context, id int64) (*identity.Account, error) {
	if s.getByIDFn != nil {
		return s.getByIDFn(ctx, id)
	}
	return nil, identity.ErrNotFound
}

func (s *stubRepository) GetAccountByUsername(ctx context.Context, name string) (*identity.Account, error) {
	if s.getByNameFn != nil {
		return s.getByNameFn(ctx, name)
	}
	return nil, identity.ErrNotFound
}

func (s *stubRepository) GetAccountByEmail(ctx context.Context, email string) (*identity.Account, error) {
	if s.getByEmailFn != nil {
		return s.getByEmailFn(ctx, email)
	}
	return nil, identity.ErrNotFound
}

func (s *stubRepository) ListAccounts(ctx context.Context) ([]identity.Account, error) {
	if s.listFn != nil {
		return s.listFn(ctx)
	}
	return make([]identity.Account, 0), nil
}

func (s *stubRepository) CreateAccount(ctx context.Context, input identity.NewAccount) (*identity.Account, error) {
	if s.createFn != nil {
		return s.createFn(ctx, input)
	}
	return nil, identity.ErrNotFound
}

func (s *stubRepository) UpdateAccount(ctx context.Context, id int64, input identity.AccountUpdate) (*identity.Account, error) {
	if s.updateFn != nil {
		return s.updateFn(ctx, id, input)
	}
	return nil, identity.ErrNotFound
}

func (s *stubRepository) DeleteAccount(ctx context.Context, id int64) error {
	if s.deleteFn != nil {
		return s.deleteFn(ctx, id)
	}
	return identity.ErrNotFound
}

func (s *stubRepository) SetActivation(ctx context.Context, id int64, active bool) error {
	if s.setActivationFn != nil {
		return s.setActivationFn(ctx, id, active)
	}
	return identity.ErrNotFound
}

func (s *stubRepository) NameExists(ctx context.Context, name string) (bool, error) {
	if s.nameExistsFn != nil {
		return s.nameExistsFn(ctx, name)
	}
	return false, nil
}

func (s *stubRepository) EmailExists(ctx context.Context, email string) (bool, error) {
	if s.emailExistsFn != nil {
		return s.emailExistsFn(ctx, email)
	}
	return false, nil
}

func (s *stubRepository) GetResidentByID(ctx context.Context, id int64) (*identity.Resident, error) {
	if s.getResidentFn != nil {
		return s.getResidentFn(ctx, id)
	}
	return nil, identity.ErrNotFound
}

func (s *stubRepository) GetResidentByUserID(ctx context.Context, userID int64) (*identity.Resident, error) {
	if s.getResidentUserFn != nil {
		return s.getResidentUserFn(ctx, userID)
	}
	return nil, identity.ErrNotFound
}

func (s *stubRepository) ListResidents(ctx context.Context, filter identity.ResidentFilter) ([]identity.ResidentWithUser, error) {
	if s.listResidentsFn != nil {
		return s.listResidentsFn(ctx, filter)
	}
	return make([]identity.ResidentWithUser, 0), nil
}

func (s *stubRepository) GetResidentsByIDs(ctx context.Context, ids []int64) ([]identity.Resident, error) {
	if s.residentsByIDsFn != nil {
		return s.residentsByIDsFn(ctx, ids)
	}
	return make([]identity.Resident, 0), nil
}

func (s *stubRepository) EnsureAdminAccount(ctx context.Context, input identity.NewAccount) (bool, error) {
	if s.ensureAdminFn != nil {
		return s.ensureAdminFn(ctx, input)
	}
	return false, nil
}

type fakeHasher struct {
	mu          sync.Mutex
	verifyCalls []string
}

func (f *fakeHasher) Hash(password string) (string, error) { return "hash(" + password + ")", nil }

func (f *fakeHasher) Verify(hash, password string) bool {
	f.mu.Lock()
	f.verifyCalls = append(f.verifyCalls, hash)
	f.mu.Unlock()
	return hash == "hash("+password+")"
}

func (f *fakeHasher) verificationHashes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.verifyCalls...)
}

type fakeTokens struct {
	subject string
	role    string
	err     error
}

func (f *fakeTokens) Issue(subject, role string) (string, error) {
	f.subject = subject
	f.role = role
	if f.err != nil {
		return "", f.err
	}
	return "token:" + subject, nil
}

type fakeGenerator struct {
	code string
	err  error
}

func (f *fakeGenerator) Generate() (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if f.code == "" {
		return "123456", nil
	}
	return f.code, nil
}

type fakeIDs struct {
	id  string
	err error
}

func (f *fakeIDs) NewID() (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if f.id == "" {
		return "registration-id", nil
	}
	return f.id, nil
}

type sentMail struct {
	to  string
	otp string
}

type fakeMailer struct {
	sent []sentMail
	err  error
}

func (f *fakeMailer) SendOTP(_ context.Context, to, otp string) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, sentMail{to: to, otp: otp})
	return nil
}

type fakeRegistrationStore struct {
	sessions map[string]identity.RegistrationSession
	ttls     map[string]time.Duration
	getErr   error
	saveErr  error
}

func newFakeRegistrationStore() *fakeRegistrationStore {
	return &fakeRegistrationStore{
		sessions: make(map[string]identity.RegistrationSession),
		ttls:     make(map[string]time.Duration),
	}
}

func (f *fakeRegistrationStore) Save(_ context.Context, id string, session identity.RegistrationSession, ttl time.Duration) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.sessions[id] = session
	f.ttls[id] = ttl
	return nil
}

func (f *fakeRegistrationStore) Get(_ context.Context, id string) (identity.RegistrationSession, error) {
	if f.getErr != nil {
		return identity.RegistrationSession{}, f.getErr
	}
	session, ok := f.sessions[id]
	if !ok {
		return identity.RegistrationSession{}, identity.ErrNotFound
	}
	return session, nil
}

func (f *fakeRegistrationStore) Delete(_ context.Context, id string) error {
	delete(f.sessions, id)
	delete(f.ttls, id)
	return nil
}

type fakeOTPStore struct {
	mu             sync.Mutex
	hashes         map[string]string
	ttls           map[string]time.Duration
	attempts       map[string]int64
	verifyAttempts map[string]int64
	forgotAttempts map[string]int64
	getErr         error
}

func newFakeOTPStore() *fakeOTPStore {
	return &fakeOTPStore{
		hashes:         make(map[string]string),
		ttls:           make(map[string]time.Duration),
		attempts:       make(map[string]int64),
		verifyAttempts: make(map[string]int64),
		forgotAttempts: make(map[string]int64),
	}
}

func (f *fakeOTPStore) Save(_ context.Context, email, hash string, ttl time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hashes[email] = hash
	f.ttls[email] = ttl
	return nil
}

func (f *fakeOTPStore) Get(_ context.Context, email string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getErr != nil {
		return "", f.getErr
	}
	hash, ok := f.hashes[email]
	if !ok {
		return "", identity.ErrNotFound
	}
	return hash, nil
}

func (f *fakeOTPStore) Delete(_ context.Context, email string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.hashes, email)
	delete(f.ttls, email)
	return nil
}

func (f *fakeOTPStore) IncrementAttempts(_ context.Context, email string, _ time.Duration) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts[email]++
	return f.attempts[email], nil
}

func (f *fakeOTPStore) IncrementVerifyAttempts(_ context.Context, email string, _ time.Duration) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.verifyAttempts[email]++
	return f.verifyAttempts[email], nil
}

func (f *fakeOTPStore) ClearVerifyAttempts(_ context.Context, email string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.verifyAttempts, email)
	return nil
}

func (f *fakeOTPStore) IncrementForgotAttempts(_ context.Context, username string, _ time.Duration) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forgotAttempts[username]++
	return f.forgotAttempts[username], nil
}

func (f *fakeOTPStore) Consume(_ context.Context, email, expectedHash string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	stored, ok := f.hashes[email]
	if !ok || stored != expectedHash {
		return false, nil
	}
	delete(f.hashes, email)
	delete(f.ttls, email)
	return true, nil
}

type testHarness struct {
	service       *identity.Service
	repo          *stubRepository
	hasher        *fakeHasher
	tokens        *fakeTokens
	registrations *fakeRegistrationStore
	otps          *fakeOTPStore
	mailer        *fakeMailer
	generator     *fakeGenerator
	ids           *fakeIDs
}

func newHarness() *testHarness {
	harness := &testHarness{
		repo:          &stubRepository{},
		hasher:        &fakeHasher{},
		tokens:        &fakeTokens{},
		registrations: newFakeRegistrationStore(),
		otps:          newFakeOTPStore(),
		mailer:        &fakeMailer{},
		generator:     &fakeGenerator{},
		ids:           &fakeIDs{},
	}
	service, err := identity.NewService(identity.Dependencies{
		Repository:      harness.repo,
		Hasher:          harness.hasher,
		Tokens:          harness.tokens,
		Registrations:   harness.registrations,
		OTPs:            harness.otps,
		Mailer:          harness.mailer,
		OTPGenerator:    harness.generator,
		RegistrationIDs: harness.ids,
		Now:             func() time.Time { return testNow },
	})
	if err != nil {
		panic(err)
	}
	harness.service = service
	return harness
}

func validRegistrationInput() identity.RegistrationInput {
	return identity.RegistrationInput{
		Name:             "alice",
		Password:         "Xk9!mQ2z",
		FullName:         "Alice Nguyen",
		Age:              int64Ptr(30),
		Phone:            "0901234567",
		Email:            "Alice@Example.COM",
		ApartmentNumbers: []string{"A101", "A101"},
	}
}

func accountFixture(id int64, name, role, email string) identity.Account {
	residentID := id
	return identity.Account{
		User: identity.User{
			ID:           id,
			Name:         name,
			PasswordHash: "hash(OldPass1!)",
			Role:         role,
			Activation:   true,
			ResidentID:   &residentID,
			DateCreated:  "05/12/2026",
		},
		Resident: &identity.Resident{
			ID:               id,
			FullName:         "Resident " + name,
			Email:            email,
			ApartmentNumbers: []string{"A101"},
			Role:             identity.ResidentRole,
		},
	}
}

func int64Ptr(value int64) *int64 {
	return &value
}

func isValidationError(err error, field, contains string) bool {
	var errs identity.ValidationErrors
	if !errors.As(err, &errs) {
		return false
	}
	message, ok := errs[field]
	return ok && strings.Contains(message, contains)
}
