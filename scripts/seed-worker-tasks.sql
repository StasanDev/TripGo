-- Give the stale-trip scanner 200 active trips with no positions.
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
    started_at
)
SELECT
    md5('tripgo-lab03-worker-trip-' || n)::uuid,
    md5('tripgo-lab03-worker-user')::uuid,
    md5('tripgo-lab03-worker-driver-' || n)::uuid,
    59.9343, 30.3351,
    59.9410, 30.3130,
    500,
    'active',
    now() - INTERVAL '1 day'
FROM generate_series(1, 200) AS trips_to_seed(n)
ON CONFLICT (id) DO NOTHING;
