-- +goose Up
CREATE TABLE refline_foundation_smoke (
    id integer PRIMARY KEY
);

-- +goose Down
DROP TABLE refline_foundation_smoke;
