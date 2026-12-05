package com.example.demo.controller;

import com.example.demo.dto.ManualUserDTO;
import com.example.demo.dto.ResidentDTO;
import com.example.demo.entity.User;
import com.example.demo.service.UserService;
import jakarta.validation.Valid;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.BindingResult;
import org.springframework.web.bind.annotation.*;

import java.util.*;

@RestController
@RequestMapping("/api/admin/users")
@CrossOrigin
public class AdminListUserController {

    @Autowired
    private UserService userService;

    @GetMapping
    public ResponseEntity<List<User>> listUsers() {
        return ResponseEntity.ok(userService.allUsers());
    }

    @PostMapping("/add")
    public ResponseEntity<?> addUser(@Valid @RequestBody ManualUserDTO manualUserDTO, BindingResult result) {
        if (result.hasErrors()) {
            return ResponseEntity.badRequest().body(result.getAllErrors());
        }
        userService.addUser(manualUserDTO);
        return ResponseEntity.ok("User created successfully");
    }

    @PostMapping("/delete/{id}")
    public ResponseEntity<String> deleteUser(@PathVariable Long id) {
        userService.deleteUser(id);
        return ResponseEntity.ok("User deleted successfully");
    }

    @PostMapping("/deactivate/{id}")
    public ResponseEntity<String> deactivateUser(@PathVariable Long id) {
        User user = userService.findById(id);
        if (user == null) {
            return ResponseEntity.status(HttpStatus.NOT_FOUND).body("User not found");
        }
        user.setActivation(false);
        userService.save(user);
        return ResponseEntity.ok("User deactivated successfully");
    }

    @PostMapping("/edit/{id}")
    public ResponseEntity<String> editUser(@PathVariable Long id, @Valid @RequestBody ResidentDTO dto) {
        boolean updated = userService.updateUser(id, dto);
        return updated ? ResponseEntity.ok("User updated successfully") : ResponseEntity.status(HttpStatus.NOT_FOUND).body("User not found");
    }

    @GetMapping("/edit/{id}")
    public ResponseEntity<?> getUserDetails(@PathVariable Long id) {
        User user = userService.findById(id);
        if (user == null) {
            return ResponseEntity.status(HttpStatus.NOT_FOUND).body("User not found");
        }
        return ResponseEntity.ok(user);
    }

    @PostMapping("/activate/{id}")
    public ResponseEntity<String> activateUser(@PathVariable Long id) {
        User user = userService.findById(id);
        if (user == null) {
            return ResponseEntity.status(HttpStatus.NOT_FOUND).body("User not found");
        }
        user.setActivation(true);
        userService.save(user);
        return ResponseEntity.ok("User activated successfully");
    }

    @GetMapping("/resident-info/{userId}")
    public ResponseEntity<?> getResidentInfo(@PathVariable Long userId) {
        User user = userService.findById(userId);
        if (user == null) {
            return ResponseEntity.status(HttpStatus.NOT_FOUND).body("User not found");
        }
        return ResponseEntity.ok(Map.of("userId", user.getId(), "residentId", user.getResidentId()));
    }

    @PostMapping("/batch/delete")
    public ResponseEntity<Map<String, Object>> batchDelete(@RequestBody Map<String, List<Long>> payload) {
        List<Long> ids = payload.getOrDefault("ids", Collections.emptyList());
        for (Long id : ids) {
            userService.deleteUser(id);
        }
        return ResponseEntity.ok(Map.of("deletedCount", ids.size()));
    }

    @PostMapping("/batch/activate")
    public ResponseEntity<Map<String, Object>> batchActivate(@RequestBody Map<String, List<Long>> payload) {
        List<Long> ids = payload.getOrDefault("ids", Collections.emptyList());
        int count = 0;
        for (Long id : ids) {
            User user = userService.findById(id);
            if (user != null) {
                user.setActivation(true);
                userService.save(user);
                count++;
            }
        }
        return ResponseEntity.ok(Map.of("activatedCount", count));
    }
}
