-- Seed for the Go billing service contract capture.
-- Run against qlnt_billing after running migrations.

TRUNCATE payments, outbox_events, billing_requests, bills RESTART IDENTITY CASCADE;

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
ON CONFLICT (id) DO UPDATE SET
  apartment_price_per_m2 = EXCLUDED.apartment_price_per_m2,
  service_fee_per_m2 = EXCLUDED.service_fee_per_m2,
  motorbike_parking_fee_by_month = EXCLUDED.motorbike_parking_fee_by_month,
  motorbike_parking_fee_by_hour = EXCLUDED.motorbike_parking_fee_by_hour,
  car_parking_fee_by_month = EXCLUDED.car_parking_fee_by_month,
  car_parking_fee_by_hour = EXCLUDED.car_parking_fee_by_hour,
  water_fee_per_m3 = EXCLUDED.water_fee_per_m3,
  electricity_fee_per_kwh = EXCLUDED.electricity_fee_per_kwh,
  updated_at = now();

INSERT INTO bills (
  id, apartment_number, apartment_id, bill_type, amount, due_date, description,
  status, created_at, qr_code_url, transaction_id, last_check_time,
  payment_error, payment_reference_code, invoice_id
) VALUES
  (1, 'A0001', 1, 'FIXED_COST',   1500000.0, '2026-12-10', 'phí thuê căn hộ A0001',   'UNPAID', '2026-12-01 08:00:00', 'https://qr.randompay.vn/', NULL, NULL, NULL, 'RF120261201080000', NULL),
  (2, 'A0001', 1, 'FIXED_COST',   300000.0,  '2026-12-10', 'phí dịch vụ căn hộA0001', 'UNPAID', '2026-12-01 08:05:00', 'https://qr.randompay.vn/', NULL, NULL, NULL, 'RF220261201080500', NULL),
  (3, 'A0002', 2, 'SERVICE_COST', 75000.0,   '2026-12-15', 'phí dịch vụ tháng 11',    'PAID',   '2026-11-20 09:00:00', 'https://qr.randompay.vn/', 'TX-LEGACY-3', '2026-11-25 10:30:00', NULL, 'RF320261120090000', NULL),
  (4, 'A0003', 3, 'ELECTRICITY',  123456.5,  '2026-12-20', 'tiền điện tháng 11',      'UNPAID', '2026-11-25 10:00:00', 'https://qr.randompay.vn/', NULL, NULL, NULL, 'RF420261125100000', NULL),
  (5, 'A0004', 4, 'WATER',        45000.0,   '2026-11-30', 'tiền nước tháng 11',      'UNPAID', '2026-11-10 11:00:00', 'https://qr.randompay.vn/', NULL, NULL, NULL, 'RF520261110110000', NULL),
  (6, 'A0005', 5, 'CONTRIBUTION', 200000.0,  NULL,         'đóng góp quỹ cộng đồng',  'UNPAID', '2026-11-05 12:00:00', 'https://qr.randompay.vn/', NULL, NULL, NULL, 'RF620261105120000', NULL);

SELECT setval(pg_get_serial_sequence('bills', 'id'), (SELECT MAX(id) FROM bills), true);
