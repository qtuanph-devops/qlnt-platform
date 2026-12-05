-- Seed for the Java core billing contract capture.
-- Run against bluemoon_db.

INSERT INTO apartment_fee_units (
  id,
  apartment_price_per_m2,
  car_parking_fee_by_hour,
  car_parking_fee_by_month,
  electricity_fee_per_kwh,
  motorbike_parking_fee_by_hour,
  motorbike_parking_fee_by_month,
  service_fee_per_m2,
  water_fee_per_m3
) VALUES (1, 300000, 15000, 1500000, 3500, 5000, 100000, 15000, 15000)
ON CONFLICT (id) DO NOTHING;

DELETE FROM bills;
INSERT INTO bills (
  id, apartment_number, amount, bill_type, created_at, description, due_date,
  invoice_id, last_check_time, payment_error, payment_reference_code,
  qr_code_url, status, transaction_id
) VALUES
  (1, 'A0001', 1500000.0, 'FIXED_COST',   '2026-12-01 08:00:00', 'phí thuê căn hộ A0001',      '2026-12-10', NULL, NULL, NULL, 'RF120261201080000', 'https://qr.randompay.vn/', 'UNPAID', NULL),
  (2, 'A0001', 300000.0,  'FIXED_COST',   '2026-12-01 08:05:00', 'phí dịch vụ căn hộA0001',    '2026-12-10', NULL, NULL, NULL, 'RF220261201080500', 'https://qr.randompay.vn/', 'UNPAID', NULL),
  (3, 'A0002', 75000.0,   'SERVICE_COST', '2026-11-20 09:00:00', 'phí dịch vụ tháng 11',       '2026-12-15', NULL, '2026-11-25 10:30:00', NULL, 'RF320261120090000', 'https://qr.randompay.vn/', 'PAID',   'TX-LEGACY-3'),
  (4, 'A0003', 123456.5,  'ELECTRICITY',  '2026-11-25 10:00:00', 'tiền điện tháng 11',         '2026-12-20', NULL, NULL, NULL, 'RF420261125100000', 'https://qr.randompay.vn/', 'UNPAID', NULL),
  (5, 'A0004', 45000.0,   'WATER',        '2026-11-10 11:00:00', 'tiền nước tháng 11',         '2026-11-30', NULL, NULL, NULL, 'RF520261110110000', 'https://qr.randompay.vn/', 'UNPAID', NULL),
  (6, 'A0005', 200000.0,  'CONTRIBUTION', '2026-11-05 12:00:00', 'đóng góp quỹ cộng đồng',     NULL,         NULL, NULL, NULL, 'RF620261105120000', 'https://qr.randompay.vn/', 'UNPAID', NULL);

SELECT setval(pg_get_serial_sequence('bills', 'id'), (SELECT MAX(id) FROM bills), true);
