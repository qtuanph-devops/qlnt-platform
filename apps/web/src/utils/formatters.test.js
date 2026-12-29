import {
  formatDate,
  formatDateTime,
  formatCurrency,
  formatBillType,
  resolveNotificationRoute,
} from "./formatters";

describe("formatters", () => {
  test("formatDate formats YYYY-MM-DD without timezone drift", () => {
    expect(formatDate("2026-12-25")).toBe("25/12/2026");
    expect(formatDate("2026-01-05")).toBe("05/01/2026");
    expect(formatDate("15/08/2026")).toBe("15/08/2026");
    expect(formatDate(null)).toBe("-");
    expect(formatDate("")).toBe("-");
  });

  test("formatDateTime handles ISO timestamps and date-only strings", () => {
    expect(formatDateTime("2026-12-25")).toBe("25/12/2026");
    expect(formatDateTime(null)).toBe("-");
    const formatted = formatDateTime("2026-12-01T08:05:00Z");
    expect(formatted).toMatch(/^\d{2}\/\d{2}\/2026 \d{2}:\d{2}$/);
  });

  test("formatCurrency formats VND values cleanly", () => {
    expect(formatCurrency(1500000)).toMatch(/1[.,]500[.,]000 ₫/);
    expect(formatCurrency("75000.00")).toMatch(/75[.,]000 ₫/);
    expect(formatCurrency(null)).toBe("-");
    expect(formatCurrency("abc")).toBe("-");
  });

  test("formatBillType translates known bill types", () => {
    expect(formatBillType("FIXED_COST")).toBe("Phí cố định");
    expect(formatBillType("ELECTRICITY")).toBe("Tiền điện");
    expect(formatBillType("CUSTOM_FEE")).toBe("Custom Fee");
    expect(formatBillType("")).toBe("-");
  });

  test("resolveNotificationRoute prevents navigating SPA to raw /api paths", () => {
    expect(
      resolveNotificationRoute("/api/user/apartment-detail?apartmentNumber=A0002", "ROLE_USER")
    ).toBe("/user/profile-user");
    expect(resolveNotificationRoute("/api/bills/123", "ROLE_USER")).toBe("/user/payment");
    expect(resolveNotificationRoute("/api/admin/bills", "ROLE_ADMIN")).toBe("/admin/bill");
    expect(resolveNotificationRoute("/user/payment", "ROLE_USER")).toBe("/user/payment");
    expect(resolveNotificationRoute("", "ROLE_USER")).toBeNull();
  });
});
