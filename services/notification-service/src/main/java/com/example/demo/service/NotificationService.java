package com.example.demo.service;

import java.time.LocalDateTime;
import java.util.List;

import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.stereotype.Service;

import com.example.demo.entity.Notification;
import com.example.demo.repository.NotificationRepository;

@Service
public class NotificationService {
    @Autowired
    private NotificationRepository notificationRepository;

    public void createNotification(Long residentId, String message, String linkHeader, String linkAPI) {
        Notification notification = new Notification();
        notification.setResidentId(residentId);
        notification.setMessage(message);
        notification.setRead(false);
        notification.setLinkHeader(linkHeader);
        notification.setLinkAPI(linkAPI);
        notification.setCreatedAt(LocalDateTime.now());

        notificationRepository.save(notification);
    }

    public List<Notification> getResidentNotifications(Long residentId) {
        return notificationRepository.findByResidentIdOrderByCreatedAtDesc(residentId);
    }

    public int getUnreadCount(Long residentId) {
        return notificationRepository.countByResidentIdAndReadFalse(residentId);
    }

    public void markAllAsRead(Long residentId) {
        notificationRepository.markAllAsRead(residentId);
    }
    
    public boolean sendNotificationToUser(Long residentId, String message) {
        try {
            if (residentId == null) {
                return false;
            }
            createNotification(residentId, message, null, null);
            return true;
        } catch (Exception e) {
            System.err.println("Lỗi khi gửi thông báo: " + e.getMessage());
            return false;
        }
    }

    public List<Notification> findByResidentAndReadFalse(Long residentId) {
        return notificationRepository.findByResidentIdAndReadFalse(residentId);
    }

    public void saveAll(List<Notification> unreadNotifications) {
        notificationRepository.saveAll(unreadNotifications);
    }
    public void deleteNotificationById(Long notificationId) {
        if (!notificationRepository.existsById(notificationId)) {
            throw new RuntimeException("Notification not found with id: " + notificationId);
        }
        notificationRepository.deleteById(notificationId);
    }
    public void markAsReadById(Long notificationId) {
        Notification notification = notificationRepository.findById(notificationId)
                .orElseThrow(() -> new RuntimeException("Notification not found with id: " + notificationId));

        if (!notification.isRead()) {
            notification.setRead(true);
            notificationRepository.save(notification);
        }
    }
    
}