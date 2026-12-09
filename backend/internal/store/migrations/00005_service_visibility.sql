-- +goose Up
-- Visibility: only public services take traffic that comes from the internet
-- (through the panel's edge). Private ones (the default) answer only callers on
-- the private network. Services that already exist start private too: their
-- owners mark the ones that must stay on the internet as public.
ALTER TABLE services ADD COLUMN public boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE services DROP COLUMN public;
