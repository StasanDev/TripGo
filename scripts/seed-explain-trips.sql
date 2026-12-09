INSERT INTO trips (
    id,
    user_id,
    driver_id,
    start_latitude,
    start_longitude,
    end_latitude,
    end_longitude,
    price,
    status,
    started_at,
    finished_at
)
SELECT
    md5('tripgo-lab03-explain-trip-' || n)::uuid,
    md5('tripgo-lab03-explain-user')::uuid,
    md5('tripgo-lab03-explain-driver-' || n)::uuid,
    59.9343, 30.3351,
    59.9410, 30.3130,
    500,
    CASE WHEN n <= 2500 THEN 'active' ELSE 'completed' END,
    CASE
        WHEN n <= 250 THEN now() - INTERVAL '30 minutes'
        WHEN n <= 2500 THEN now()
        ELSE now() - INTERVAL '1 day'
    END,
    CASE WHEN n > 2500 THEN now() - INTERVAL '23 hours' END
FROM generate_series(1, 10000) AS trips_to_seed(n)
ON CONFLICT (id) DO NOTHING;

ANALYZE trips;
