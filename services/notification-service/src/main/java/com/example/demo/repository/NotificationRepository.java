package com.example.demo.repository;

import com.example.demo.entity.Notification;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

import java.util.List;

public interface NotificationRepository extends JpaRepository<Notification, Long> {
    List<Notification> findByResidentIdOrderByCreatedAtDesc(Long residentId);
    int countByResidentIdAndReadFalse(Long residentId);

    @Modifying
    @Query("UPDATE Notification n SET n.read = true WHERE n.residentId = :residentId AND n.read = false")
    void markAllAsRead(@Param("residentId") Long residentId);

    List<Notification> findByResidentIdAndReadFalse(Long residentId);

}