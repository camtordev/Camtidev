package test.camtidev.frs;

import org.springframework.boot.CommandLineRunner;
import org.springframework.stereotype.Component;

/** Seeds one user per role and two customers on an empty database. */
@Component
public class DataSeeder implements CommandLineRunner {
    private final UserRepository users;
    private final CustomerRepository customers;

    public DataSeeder(UserRepository users, CustomerRepository customers) {
        this.users = users;
        this.customers = customers;
    }

    @Override
    public void run(String... args) {
        seedUser("admin@f-rs.test", Role.ADMIN);
        seedUser("staff@f-rs.test", Role.STAFF);
        if (customers.count() == 0) {
            seedCustomer("Ana Torres", "ana.torres@clientes.test");
            seedCustomer("Bruno Díaz", "bruno.diaz@clientes.test");
        }
    }

    private void seedUser(String email, Role role) {
        if (users.findByEmail(email).isEmpty()) {
            AppUser u = new AppUser();
            u.email = email;
            u.passwordHash = Passwords.hash("password");
            u.role = role;
            users.save(u);
        }
    }

    private void seedCustomer(String name, String email) {
        Customer c = new Customer();
        c.name = name;
        c.email = email;
        customers.save(c);
    }
}
