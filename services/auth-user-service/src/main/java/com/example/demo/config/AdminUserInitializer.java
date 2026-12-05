package com.example.demo.config;

import com.example.demo.entity.User;
import com.example.demo.repository.UserRepository;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.CommandLineRunner;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Component;

@Component
public class AdminUserInitializer implements CommandLineRunner {

    @Autowired
    private UserRepository userRepository;

    @Autowired
    private PasswordEncoder passwordEncoder;

    @Override
    public void run(String... args) {
        if (!userRepository.existsByName("admin")) {
            User adminUser = new User();
            adminUser.setResidentId(1L);
            adminUser.setName("admin");
            adminUser.setPassword(passwordEncoder.encode("1234567890"));
            adminUser.setRole("ADMIN");
            adminUser.setActivation(true);
            adminUser.setDateCreated("26/03/2025");
            userRepository.save(adminUser);

            System.out.println("Admin user created successfully!");
        }
    }
}
