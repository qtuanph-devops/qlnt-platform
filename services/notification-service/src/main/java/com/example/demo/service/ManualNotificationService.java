package com.example.demo.service;


import com.example.demo.entity.ManualNotification;
import com.example.demo.repository.ManualNotificationRepository;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.stereotype.Service;

import java.time.LocalDateTime;
import java.util.List;
import java.util.Set;

@Service
public class ManualNotificationService {

    private final ManualNotificationRepository manualNotificationRepository;

    @Autowired
    public ManualNotificationService(ManualNotificationRepository manualNotificationRepository) {
        this.manualNotificationRepository = manualNotificationRepository;
    }

    public List<ManualNotification> getAllManualNotifications() {
        return manualNotificationRepository.findAll();
    }

    public ManualNotification createManualNotification(List<Long> residentIds, String message) {
        ManualNotification manualNotification = new ManualNotification();
        manualNotification.setResidentIds(residentIds);
        manualNotification.setMessage(message);
        manualNotification.setCreatedAt(LocalDateTime.now());

        return manualNotificationRepository.save(manualNotification);
    }
}
