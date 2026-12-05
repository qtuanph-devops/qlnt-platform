CREATE TABLE residents (
    id BIGSERIAL PRIMARY KEY,
    full_name TEXT NOT NULL,
    email TEXT NOT NULL UNIQUE,
    phone TEXT,
    age BIGINT,
    gender TEXT,
    role TEXT NOT NULL DEFAULT 'RESIDENT',
    status TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'USER',
    activation BOOLEAN NOT NULL DEFAULT true,
    resident_id BIGINT NULL REFERENCES residents (id) ON DELETE SET NULL,
    date_created TEXT NOT NULL
);

CREATE UNIQUE INDEX users_resident_id_key ON users (resident_id) WHERE resident_id IS NOT NULL;
CREATE INDEX users_role_idx ON users (role);
CREATE INDEX users_activation_idx ON users (activation);
CREATE INDEX residents_full_name_lower_idx ON residents (lower(full_name));
CREATE INDEX residents_status_idx ON residents (status);

CREATE TABLE resident_apartment_numbers (
    resident_id BIGINT NOT NULL REFERENCES residents (id) ON DELETE CASCADE,
    apartment_number TEXT NOT NULL,
    PRIMARY KEY (resident_id, apartment_number)
);
