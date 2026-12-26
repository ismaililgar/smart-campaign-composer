-- The role that serves requests. It reads what the app needs and changes nothing.
-- Every later migration grants it what its own tables need.
--
-- A role belongs to the whole server, unlike the rest of this file: another
-- database may have made it already, or be making it right now. It gets its
-- password and login from api on startup.
DO $$
BEGIN
    CREATE ROLE campaign_app NOLOGIN;
EXCEPTION WHEN duplicate_object OR unique_violation THEN NULL;
END $$;

DO $$
BEGIN
    EXECUTE format('REVOKE TEMPORARY ON DATABASE %I FROM PUBLIC', current_database());
END $$;

GRANT SELECT ON people, cart_additions, orders TO campaign_app;
