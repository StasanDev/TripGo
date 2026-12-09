WITH fixture_ids AS (
    SELECT md5('tripgo-lab03-explain-trip-' || n)::uuid AS id
    FROM generate_series(1, 10000) AS trips_to_remove(n)
), deleted AS (
    DELETE FROM trips AS trip
    USING fixture_ids AS fixture
    WHERE trip.id = fixture.id
      AND trip.user_id = md5('tripgo-lab03-explain-user')::uuid
    RETURNING trip.id
)
SELECT count(*) AS deleted_explain_trips FROM deleted;
