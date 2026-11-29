-- Dev events owned by the seeded organizer (auth 000002). Start times are 19:00 WIB.
INSERT INTO events (id, organizer_id, name, venue, starts_at, price, quota, remaining) VALUES
    ('0193f1c3-0000-7000-8000-000000000001', '0193f1c2-0000-7000-8000-000000000001', 'Senandung Senja: Tur Akhir Tahun',  'Istora Senayan, Jakarta',              date_trunc('day', now()) + interval '18 days 12 hours', 450000,  500,  500),
    ('0193f1c3-0000-7000-8000-000000000002', '0193f1c2-0000-7000-8000-000000000001', 'Arsitektur Event-Driven dengan Go', 'Sabuga ITB, Bandung',                  date_trunc('day', now()) + interval '9 days 12 hours',  150000,  200,  200),
    ('0193f1c3-0000-7000-8000-000000000003', '0193f1c2-0000-7000-8000-000000000001', 'Festival Jazz Kota Tua',            'Taman Fatahillah, Jakarta',            date_trunc('day', now()) + interval '33 days 12 hours', 325000,  800,  800),
    ('0193f1c3-0000-7000-8000-000000000004', '0193f1c2-0000-7000-8000-000000000001', 'Workshop RabbitMQ untuk Pemula',    'Graha Sabha Pramana, Yogyakarta',      date_trunc('day', now()) + interval '5 days 12 hours',  75000,   60,   60),
    ('0193f1c3-0000-7000-8000-000000000005', '0193f1c2-0000-7000-8000-000000000001', 'Malam Akustik Braga',               'Gedung Merdeka, Bandung',              date_trunc('day', now()) + interval '24 days 12 hours', 120000,  150,  150),
    ('0193f1c3-0000-7000-8000-000000000006', '0193f1c2-0000-7000-8000-000000000001', 'Tur Stand-up Nusantara',            'Dyandra Convention Center, Surabaya',  date_trunc('day', now()) + interval '47 days 12 hours', 200000, 1200, 1200)
ON CONFLICT DO NOTHING;
