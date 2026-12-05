package com.example.demo.entity;

import jakarta.persistence.*;
import lombok.*;

import java.time.LocalDateTime;
import java.util.List;


@Entity
@Table(name = "manualNotifications")
@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
@ToString
public class ManualNotification {
    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @ElementCollection(fetch = FetchType.EAGER)
    @CollectionTable(
            name = "manualNotification_residents",
            joinColumns = @JoinColumn(name = "manualNotification_id")
    )
    @Column(name = "resident_id")
    private List<Long> residentIds;

    @Column(nullable = false)
    private String message;

    @Column(name = "created_at", nullable = false)
    private LocalDateTime createdAt;
}