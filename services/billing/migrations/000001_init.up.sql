-- Billing service initial schema.
--
-- bills mirrors the Java core columns but uses NUMERIC(14,2) for money and
-- TIMESTAMPTZ for timestamps. apartment_id is an optional audit snapshot; the
-- public contract still keys off apartment_number.

CREATE TABLE bills (
  id BIGSERIAL PRIMARY KEY,
  apartment_number VARCHAR(50) NOT NULL,
  apartment_id BIGINT,
  bill_type VARCHAR(20) NOT NULL,
  amount NUMERIC(14,2) NOT NULL,
  due_date DATE,
  description TEXT,
  status VARCHAR(20) NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  qr_code_url TEXT,
  transaction_id VARCHAR(255),
  last_check_time TIMESTAMPTZ,
  payment_error TEXT,
  payment_reference_code VARCHAR(64),
  invoice_id BIGINT,
  version BIGINT NOT NULL DEFAULT 0
);

CREATE INDEX idx_bills_apartment_number ON bills(apartment_number);
CREATE INDEX idx_bills_status ON bills(status);
CREATE INDEX idx_bills_due_date ON bills(due_date);
CREATE INDEX idx_bills_bill_type ON bills(bill_type);
CREATE INDEX idx_bills_payment_reference_code ON bills(payment_reference_code);

CREATE TABLE apartment_fee_units (
  id BIGINT PRIMARY KEY,
  apartment_price_per_m2 BIGINT NOT NULL,
  service_fee_per_m2 BIGINT NOT NULL,
  motorbike_parking_fee_by_month BIGINT NOT NULL,
  motorbike_parking_fee_by_hour BIGINT NOT NULL,
  car_parking_fee_by_month BIGINT NOT NULL,
  car_parking_fee_by_hour BIGINT NOT NULL,
  water_fee_per_m3 BIGINT NOT NULL,
  electricity_fee_per_kwh BIGINT NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO apartment_fee_units (
  id,
  apartment_price_per_m2,
  service_fee_per_m2,
  motorbike_parking_fee_by_month,
  motorbike_parking_fee_by_hour,
  car_parking_fee_by_month,
  car_parking_fee_by_hour,
  water_fee_per_m3,
  electricity_fee_per_kwh
) VALUES (1, 300000, 15000, 100000, 5000, 1500000, 15000, 15000, 3500)
ON CONFLICT (id) DO NOTHING;

CREATE TABLE payments (
  id BIGSERIAL PRIMARY KEY,
  bill_id BIGINT NOT NULL REFERENCES bills(id) ON DELETE CASCADE,
  provider VARCHAR(20) NOT NULL,
  provider_transaction_id VARCHAR(255),
  amount NUMERIC(14,2) NOT NULL,
  status VARCHAR(20) NOT NULL,
  paid_at TIMESTAMPTZ,
  confirmed_by VARCHAR(255),
  raw_payload JSONB,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_payments_bill_id ON payments(bill_id);
CREATE UNIQUE INDEX uq_payments_provider_transaction
  ON payments(provider, provider_transaction_id)
  WHERE provider_transaction_id IS NOT NULL;

CREATE TABLE outbox_events (
  id BIGSERIAL PRIMARY KEY,
  aggregate_type VARCHAR(50) NOT NULL,
  aggregate_id BIGINT NOT NULL,
  event_type VARCHAR(80) NOT NULL,
  payload JSONB NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  published_at TIMESTAMPTZ
);

CREATE INDEX idx_outbox_events_unpublished ON outbox_events(created_at)
  WHERE published_at IS NULL;

CREATE TABLE billing_requests (
  request_id VARCHAR(128) PRIMARY KEY,
  request_type VARCHAR(50) NOT NULL,
  response JSONB,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
