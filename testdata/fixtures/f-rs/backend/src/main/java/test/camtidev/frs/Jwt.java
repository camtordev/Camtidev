package test.camtidev.frs;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.Base64;
import java.util.Map;
import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;

/** Minimal HS256 JWT with the claims sub, role and exp. */
@Component
public class Jwt {
    private static final Base64.Encoder ENC = Base64.getUrlEncoder().withoutPadding();
    private static final Base64.Decoder DEC = Base64.getUrlDecoder();
    private final byte[] secret;

    public Jwt(@Value("${app.jwt.secret}") String secret) {
        this.secret = secret.getBytes(StandardCharsets.UTF_8);
    }

    public String issue(String email, Role role) {
        long exp = System.currentTimeMillis() / 1000 + 3600;
        String header = ENC.encodeToString("{\"alg\":\"HS256\",\"typ\":\"JWT\"}".getBytes(StandardCharsets.UTF_8));
        String payload = ENC.encodeToString(String.format("{\"sub\":\"%s\",\"role\":\"%s\",\"exp\":%d}",
                email, role, exp).getBytes(StandardCharsets.UTF_8));
        return header + "." + payload + "." + sign(header + "." + payload);
    }

    /** Returns sub and role of a valid, unexpired token, or null. */
    public Map<String, String> verify(String token) {
        String[] parts = token.split("\\.");
        if (parts.length != 3 || !MessageDigest.isEqual(sign(parts[0] + "." + parts[1]).getBytes(),
                parts[2].getBytes())) {
            return null;
        }
        String json = new String(DEC.decode(parts[1]), StandardCharsets.UTF_8);
        long exp = Long.parseLong(json.replaceAll(".*\"exp\":(\\d+).*", "$1"));
        if (exp < System.currentTimeMillis() / 1000) {
            return null;
        }
        return Map.of("sub", json.replaceAll(".*\"sub\":\"([^\"]*)\".*", "$1"),
                "role", json.replaceAll(".*\"role\":\"([^\"]*)\".*", "$1"));
    }

    private String sign(String data) {
        try {
            Mac mac = Mac.getInstance("HmacSHA256");
            mac.init(new SecretKeySpec(secret, "HmacSHA256"));
            return ENC.encodeToString(mac.doFinal(data.getBytes(StandardCharsets.UTF_8)));
        } catch (Exception e) {
            throw new IllegalStateException(e);
        }
    }
}
