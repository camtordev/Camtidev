package test.camtidev.frs;

import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.util.Map;
import org.springframework.stereotype.Component;
import org.springframework.web.filter.OncePerRequestFilter;

/** Requires a valid JWT on /api/** except login and health; /api/users needs ADMIN. */
@Component
public class AuthFilter extends OncePerRequestFilter {
    private final Jwt jwt;

    public AuthFilter(Jwt jwt) {
        this.jwt = jwt;
    }

    @Override
    protected void doFilterInternal(HttpServletRequest req, HttpServletResponse res, FilterChain chain)
            throws ServletException, IOException {
        res.setHeader("Access-Control-Allow-Origin", "*");
        res.setHeader("Access-Control-Allow-Headers", "Authorization, Content-Type");
        res.setHeader("Access-Control-Allow-Methods", "GET, POST, OPTIONS");
        String path = req.getRequestURI();
        if ("OPTIONS".equals(req.getMethod()) || !path.startsWith("/api/") || path.equals("/api/health")
                || path.equals("/api/auth/login")) {
            chain.doFilter(req, res);
            return;
        }
        String header = req.getHeader("Authorization");
        Map<String, String> claims = header != null && header.startsWith("Bearer ")
                ? jwt.verify(header.substring(7)) : null;
        if (claims == null) {
            res.sendError(401);
            return;
        }
        if (path.startsWith("/api/users") && !Role.ADMIN.name().equals(claims.get("role"))) {
            res.sendError(403);
            return;
        }
        req.setAttribute("role", claims.get("role"));
        chain.doFilter(req, res);
    }
}
