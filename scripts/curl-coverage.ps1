$BASE = "http://localhost:30090"

Write-Host "=== 1. Gateway Health ===" -ForegroundColor Cyan
curl.exe -s -w "`nHTTP %{http_code}`n" "$BASE/healthz"
curl.exe -s -w "`nHTTP %{http_code}`n" "$BASE/readyz"

Write-Host "`n=== 2. Identity: Login Admin ===" -ForegroundColor Cyan
$loginJson = '{"username":"admin","password":"admin123"}' | curl.exe -s -X POST "$BASE/api/auth/login" -H "Content-Type: application/json" --data-binary "@-"
$token = $loginJson.Trim()
if (-not $token) {
  Write-Error "Login failed, cannot extract JWT token"
  exit 1
}
Write-Host "Login OK (JWT length: $($token.Length))"
$AUTH = "Authorization: Bearer $token"

Write-Host "`n=== 3. Property: Create, List, Update, Delete Apartment ===" -ForegroundColor Cyan
'{"apartmentNumber":"P101","roomNumber":"P101","floor":1,"area":50,"status":"VACANT"}' | curl.exe -s -w "`nHTTP %{http_code}`n" -X POST "$BASE/api/admin/apartment-list/add-apartment" -H $AUTH -H "Content-Type: application/json" --data-binary "@-"
curl.exe -s -w "`nHTTP %{http_code}`n" -H $AUTH "$BASE/api/apartments/floors"
$aptList = curl.exe -s -H $AUTH "$BASE/api/apartments/list"
Write-Host $aptList
$aptId = ($aptList | ConvertFrom-Json)[0].id
if ($aptId) {
  Write-Host "Created Apartment ID: $aptId"
  "{`"id`":$aptId,`"apartmentNumber`":`"P101`",`"floor`":1,`"area`":55,`"status`":`"VACANT`"}" | curl.exe -s -w "`nHTTP %{http_code}`n" -X POST "$BASE/api/admin/apartment-list/edit-apartment" -H $AUTH -H "Content-Type: application/json" --data-binary "@-"
}

Write-Host "`n=== 4. Billing: Fee Units, Create Bill, List, Utility Bills ===" -ForegroundColor Cyan
curl.exe -s -w "`nHTTP %{http_code}`n" -H $AUTH "$BASE/api/fee-units"
'{"apartmentNumber":"P101","billType":"SERVICE","amount":750000,"dueDate":"2026-12-31","description":"Phi dich vu T12"}' | curl.exe -s -w "`nHTTP %{http_code}`n" -X POST "$BASE/api/admin/bills" -H $AUTH -H "Content-Type: application/json" --data-binary "@-"
$billsList = curl.exe -s -H $AUTH "$BASE/api/admin/bills"
Write-Host $billsList
curl.exe -s -w "`nHTTP %{http_code}`n" -H $AUTH "$BASE/api/utility-bills"

Write-Host "`n=== 5. Notification: Check & Admin Manual ===" -ForegroundColor Cyan
curl.exe -s -w "`nHTTP %{http_code}`n" -H $AUTH "$BASE/api/notifications/check"
curl.exe -s -w "`nHTTP %{http_code}`n" -H $AUTH "$BASE/api/admin/notifications/manual"
