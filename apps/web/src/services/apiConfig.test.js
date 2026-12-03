import api from './apiConfig';

describe('api client', () => {
  const originalAdapter = api.defaults.adapter;

  afterEach(() => {
    api.defaults.adapter = originalAdapter;
    localStorage.clear();
    jest.restoreAllMocks();
  });

  it('uses the configured API base URL and attaches the saved bearer token', async () => {
    const adapter = jest.fn(async (config) => ({
      data: {},
      status: 200,
      statusText: 'OK',
      headers: {},
      config,
    }));
    api.defaults.adapter = adapter;
    localStorage.setItem('token', 'test-token');

    await api.get('/health');

    const request = adapter.mock.calls[0][0];
    const expectedBase = process.env.REACT_APP_API_BASE_URL
      ? `${process.env.REACT_APP_API_BASE_URL}/api`
      : 'http://localhost:9090/api';

    expect(request.baseURL).toBe(expectedBase);
    expect(request.headers.Authorization).toBe('Bearer test-token');
  });
});
