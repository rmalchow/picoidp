-- The first migration does nothing. It exists so that the whole migration path
-- (embed, goose provider, version table, newer-schema check) runs from the very
-- first start; the first table arrives with 00002. See ../README.md.

-- +goose Up
SELECT 1;
