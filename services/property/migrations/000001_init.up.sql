-- Property service initial schema.

CREATE TABLE apartments (
  id BIGSERIAL PRIMARY KEY,
  apartment_number VARCHAR(50) NOT NULL UNIQUE,
  room_number VARCHAR(50) NOT NULL,
  floor INTEGER,
  area NUMERIC(10,2),
  status VARCHAR(20),
  type VARCHAR(20),
  version BIGINT NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_apartments_floor ON apartments(floor);
CREATE INDEX idx_apartments_status ON apartments(status);

CREATE TABLE resident_projection (
  resident_id BIGINT PRIMARY KEY,
  full_name VARCHAR(255) NOT NULL,
  email VARCHAR(255),
  phone VARCHAR(50),
  age BIGINT,
  gender VARCHAR(20),
  status VARCHAR(20),
  role VARCHAR(20),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE apartment_occupancies (
  id BIGSERIAL PRIMARY KEY,
  apartment_id BIGINT NOT NULL REFERENCES apartments(id) ON DELETE CASCADE,
  resident_id BIGINT NOT NULL,
  start_date DATE,
  end_date DATE,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uq_occupancy_active
  ON apartment_occupancies(apartment_id, resident_id)
  WHERE status = 'ACTIVE';
CREATE INDEX idx_occupancy_resident ON apartment_occupancies(resident_id);
CREATE INDEX idx_occupancy_status ON apartment_occupancies(status);
