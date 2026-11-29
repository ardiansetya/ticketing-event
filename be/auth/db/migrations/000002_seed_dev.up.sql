-- Dev accounts (password: password123). The organizer id is referenced by event's seed events.
INSERT INTO users (id, email, password_hash, role) VALUES
    ('0193f1c2-0000-7000-8000-000000000001', 'organizer@tiketku.test', '$2a$10$LCEF1c1oigehQKjnC0whaOlW.pxjCXNWhYFNpYmqVhyL8PS2SD/d2', 'organizer'),
    ('0193f1c2-0000-7000-8000-000000000002', 'pembeli@tiketku.test',   '$2a$10$LCEF1c1oigehQKjnC0whaOlW.pxjCXNWhYFNpYmqVhyL8PS2SD/d2', 'buyer')
ON CONFLICT DO NOTHING;
