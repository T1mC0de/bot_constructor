DO $$
BEGIN
    IF to_regclass('public.spike_orders_received_at_id_idx') IS NULL THEN
        RAISE EXCEPTION 'expected the order chronology index';
    END IF;

    BEGIN
        INSERT INTO spike_orders (answer) VALUES ('rollback probe');
        INSERT INTO spike_orders (answer) VALUES ('');
        RAISE EXCEPTION 'expected the database to reject an empty answer';
    EXCEPTION
        WHEN check_violation THEN NULL;
    END;

    IF EXISTS (SELECT 1 FROM spike_orders WHERE answer = 'rollback probe') THEN
        RAISE EXCEPTION 'a row survived the failed write';
    END IF;
END;
$$;
