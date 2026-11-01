package test.camtidev.frs;

import jakarta.validation.Valid;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.FieldError;
import org.springframework.web.bind.MethodArgumentNotValidException;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class ApiController {
    private final CustomerRepository customers;
    private final UserRepository users;
    private final Jwt jwt;

    public ApiController(CustomerRepository customers, UserRepository users, Jwt jwt) {
        this.customers = customers;
        this.users = users;
        this.jwt = jwt;
    }

    public record Login(String email, String password) {
    }

    @GetMapping("/api/health")
    public Map<String, String> health() {
        return Map.of("status", "ok", "service", "f-rs-backend");
    }

    @PostMapping("/api/auth/login")
    public ResponseEntity<Map<String, String>> login(@RequestBody Login login) {
        return users.findByEmail(login.email())
                .filter(u -> Passwords.matches(login.password(), u.passwordHash))
                .map(u -> ResponseEntity.ok(Map.of("token", jwt.issue(u.email, u.role), "role", u.role.name())))
                .orElse(ResponseEntity.status(HttpStatus.UNAUTHORIZED)
                        .body(Map.of("message", "Credenciales incorrectas.")));
    }

    @GetMapping("/api/customers")
    public List<Customer> list() {
        return customers.findAll();
    }

    @PostMapping("/api/customers")
    public ResponseEntity<Object> create(@Valid @RequestBody Customer customer) {
        if (customers.existsByEmail(customer.email)) {
            return ResponseEntity.unprocessableEntity()
                    .body(Map.of("errors", Map.of("email", "El correo electrónico ya está en uso.")));
        }
        return ResponseEntity.status(HttpStatus.CREATED).body(customers.save(customer));
    }

    @GetMapping("/api/users")
    public List<Map<String, String>> users() {
        return users.findAll().stream().map(u -> Map.of("email", u.email, "role", u.role.name())).toList();
    }

    @ExceptionHandler(MethodArgumentNotValidException.class)
    public ResponseEntity<Map<String, Object>> invalid(MethodArgumentNotValidException e) {
        Map<String, String> errors = new HashMap<>();
        for (FieldError f : e.getBindingResult().getFieldErrors()) {
            errors.putIfAbsent(f.getField(), f.getDefaultMessage());
        }
        return ResponseEntity.unprocessableEntity().body(Map.of("errors", errors));
    }
}
