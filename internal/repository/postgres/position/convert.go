package repository

import (
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

func scanList(rows pgx.Rows) ([]trip.TripPosition, error) {
	list := make([]trip.TripPosition, 0)
	for rows.Next() {
		pos, err := scanPos(rows)
		if err != nil {
			return []trip.TripPosition{}, fmt.Errorf("scan trip position list: %w", err)
		}
		list = append(list, pos)
	}
	return list, rows.Err()
}

func scanPos(row pgx.Row) (trip.TripPosition, error) {
	var pos trip.TripPosition
	err := row.Scan(
		&pos.ID, &pos.TripID, &pos.Coordinates.Latitude,
		&pos.Coordinates.Longitude, &pos.RecordedAt,
	)
	if err != nil {
		return trip.TripPosition{}, fmt.Errorf("scan position: %w", err)
	}
	return pos, nil
}
