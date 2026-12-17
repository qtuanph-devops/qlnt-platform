package com.example.demo.propertyclient;

import com.example.demo.propertyclient.dto.ApartmentSnapshot;
import com.example.demo.propertyclient.dto.AssignOccupantResult;
import com.example.demo.propertyclient.dto.Occupant;
import com.example.demo.propertyclient.dto.RemoveOccupantResult;
import com.example.demo.propertyclient.dto.ResidentApartment;
import com.example.demo.propertyclient.dto.ResidentProjection;
import com.example.demo.propertyclient.dto.SyncApartmentsResult;

import java.util.List;
import java.util.Set;

/**
 * Client cho internal API của Property service.
 *
 * <p>Contract: {@code services/property/api/internal-openapi.yaml}. Mọi request
 * gửi header {@code X-Internal-Token}; API này chỉ dùng cho traffic
 * service-to-service trong cluster, không expose qua ingress.</p>
 *
 * <p>Quy ước lỗi:</p>
 * <ul>
 *   <li>HTTP 404 &rarr; {@link PropertyNotFoundException}.</li>
 *   <li>4xx/5xx khác hoặc lỗi transport &rarr; {@link PropertyClientException}
 *       (có status/body nếu là response lỗi).</li>
 * </ul>
 *
 * <p>Các method ghi đều idempotent theo contract của Property; client không tự
 * retry để tránh che giấu lỗi nghiệp vụ.</p>
 */
public interface PropertyClient {

    /**
     * Lấy apartment theo ID.
     *
     * @throws PropertyNotFoundException nếu không tồn tại
     * @throws PropertyClientException   nếu Property trả lỗi khác hoặc không
     *                                   kết nối được
     */
    ApartmentSnapshot getApartment(long id);

    /**
     * Lấy apartment theo apartment number (so khớp chính xác,
     * case-sensitive).
     */
    ApartmentSnapshot getApartmentByNumber(String number);

    /**
     * Danh sách occupant đang {@code ACTIVE}, sắp xếp theo {@code residentId}.
     */
    List<Occupant> listOccupants(long apartmentId);

    /**
     * Gán resident vào apartment. Idempotent theo cặp
     * {@code (apartmentId, residentId)}.
     *
     * @param requestId dedupe/audit key tùy chọn; có thể null
     */
    AssignOccupantResult assignOccupant(long apartmentId, long residentId, String requestId);

    /**
     * Kết thúc occupancy của resident. Idempotent: gọi lại khi không còn
     * occupancy {@code ACTIVE} trả {@code becameVacant=false}.
     */
    RemoveOccupantResult removeOccupant(long apartmentId, long residentId);

    /**
     * Danh sách apartment mà resident đang có occupancy {@code ACTIVE}.
     */
    List<ResidentApartment> listResidentApartments(long residentId);

    /**
     * Full-set sync apartment của resident: set gửi lên thay thế toàn bộ set
     * hiện tại (thêm phần thiếu, xóa phần thừa), không phải append.
     *
     * @param apartmentNumbers set đích; không được null
     */
    SyncApartmentsResult syncResidentApartments(long residentId, Set<String> apartmentNumbers);

    /**
     * Upsert read model {@code resident_projection}. Không thay đổi occupancy.
     *
     * @throws PropertyClientException nếu Property trả 400 (residentId không
     *                                   khớp path) hoặc lỗi khác
     */
    void upsertResidentProjection(ResidentProjection projection);

    /**
     * Xóa read model {@code resident_projection}. Idempotent: 204 kể cả khi
     * projection không tồn tại.
     *
     * <p>Không tự kết thúc occupancy; caller phải gọi
     * {@link #removeOccupant(long, long)} trước nếu cần.</p>
     */
    void deleteResidentProjection(long residentId);
}
