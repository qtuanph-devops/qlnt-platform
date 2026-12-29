// Shared display formatters for Vietnamese dates, currency, and bill types.

export function formatDate(value) {
  if (value === null || value === undefined || value === "") {
    return "-";
  }
  const str = String(value).trim();
  if (!str) {
    return "-";
  }

  // Handle date-only YYYY-MM-DD directly to avoid timezone shifting.
  const dateOnlyMatch = /^(\d{4})-(\d{2})-(\d{2})$/.exec(str);
  if (dateOnlyMatch) {
    const [, year, month, day] = dateOnlyMatch;
    return `${day}/${month}/${year}`;
  }

  // Already formatted DD/MM/YYYY.
  if (/^\d{2}\/\d{2}\/\d{4}$/.test(str)) {
    return str;
  }

  const parsed = new Date(str);
  if (Number.isNaN(parsed.getTime())) {
    return str;
  }
  const day = String(parsed.getDate()).padStart(2, "0");
  const month = String(parsed.getMonth() + 1).padStart(2, "0");
  const year = parsed.getFullYear();
  return `${day}/${month}/${year}`;
}

export function formatDateTime(value) {
  if (value === null || value === undefined || value === "") {
    return "-";
  }
  const str = String(value).trim();
  if (!str) {
    return "-";
  }
  if (/^\d{4}-\d{2}-\d{2}$/.test(str) || /^\d{2}\/\d{2}\/\d{4}$/.test(str)) {
    return formatDate(str);
  }
  const parsed = new Date(str);
  if (Number.isNaN(parsed.getTime())) {
    return str;
  }
  const day = String(parsed.getDate()).padStart(2, "0");
  const month = String(parsed.getMonth() + 1).padStart(2, "0");
  const year = parsed.getFullYear();
  const hours = String(parsed.getHours()).padStart(2, "0");
  const minutes = String(parsed.getMinutes()).padStart(2, "0");
  return `${day}/${month}/${year} ${hours}:${minutes}`;
}

export function formatCurrency(value) {
  if (value === null || value === undefined || value === "") {
    return "-";
  }
  const num = Number(value);
  if (!Number.isFinite(num)) {
    return "-";
  }
  return `${new Intl.NumberFormat("vi-VN", { maximumFractionDigits: 0 }).format(num)} ₫`;
}

const BILL_TYPE_LABELS = {
  FIXED_COST: "Phí cố định",
  SERVICE_COST: "Phí dịch vụ",
  ELECTRICITY: "Tiền điện",
  WATER: "Tiền nước",
  CONTRIBUTION: "Đóng góp",
  PARKING: "Phí gửi xe",
};

export function formatBillType(value) {
  if (!value) {
    return "-";
  }
  const key = String(value).trim().toUpperCase();
  if (BILL_TYPE_LABELS[key]) {
    return BILL_TYPE_LABELS[key];
  }
  return key
    .toLowerCase()
    .split("_")
    .filter(Boolean)
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
    .join(" ");
}

export function resolveNotificationRoute(linkAPI, role) {
  if (!linkAPI || typeof linkAPI !== "string") {
    return null;
  }
  const trimmed = linkAPI.trim();
  if (!trimmed) {
    return null;
  }
  if (trimmed.startsWith("/user/") || trimmed.startsWith("/admin/")) {
    return trimmed;
  }
  if (trimmed.startsWith("/api/")) {
    const lower = trimmed.toLowerCase();
    const isAdmin = role === "ROLE_ADMIN" || role === "ADMIN";
    if (lower.includes("bill") || lower.includes("payment")) {
      return isAdmin ? "/admin/bill" : "/user/payment";
    }
    return isAdmin ? "/admin/apartment" : "/user/profile-user";
  }
  return null;
}
