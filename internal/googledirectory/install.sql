-- Install after Humagen has created public.humagen_state. Run as its owner.
BEGIN;

LOCK TABLE public.humagen_state IN ACCESS SHARE MODE;

CREATE SCHEMA IF NOT EXISTS humagen_directory;
REVOKE ALL ON SCHEMA humagen_directory FROM PUBLIC;

CREATE TABLE IF NOT EXISTS humagen_directory.tenant_logins (
    login_role oid PRIMARY KEY,
    tenant text COLLATE "C" NOT NULL CHECK (tenant <> '')
);
REVOKE ALL ON TABLE humagen_directory.tenant_logins FROM PUBLIC;

CREATE OR REPLACE FUNCTION humagen_directory.disable_google_signin(expected_tenant text, google_subject text)
RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $function$
DECLARE
    assigned_tenant text;
    binding_key text;
    binding jsonb;
    person_id text;
    lifecycle bytea;
    disabled constant bytea := convert_to('"disabled"', 'UTF8');
    legacy boolean;
BEGIN
    SELECT assignment.tenant INTO assigned_tenant
      FROM humagen_directory.tenant_logins AS assignment
      JOIN pg_roles AS login ON login.oid = assignment.login_role
     WHERE login.rolname = session_user
       AND login.rolcanlogin AND NOT login.rolinherit
       AND NOT (login.rolsuper OR login.rolcreaterole OR login.rolcreatedb OR login.rolreplication OR login.rolbypassrls)
       AND NOT EXISTS (SELECT FROM pg_auth_members WHERE member = login.oid);
    IF assigned_tenant IS NULL OR assigned_tenant COLLATE "C" IS DISTINCT FROM expected_tenant
       OR has_any_column_privilege(session_user, 'public.humagen_state', 'SELECT,INSERT,UPDATE,REFERENCES')
       OR has_table_privilege(session_user, 'public.humagen_state', 'DELETE,TRUNCATE,TRIGGER,MAINTAIN') THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'directory login is not restricted to this tenant';
    END IF;
    -- NULL checks the connection before calling Google, without touching any sign-in.
    IF google_subject IS NULL THEN
        RETURN;
    END IF;
    IF google_subject = '' OR google_subject COLLATE "C" ~ '[[:cntrl:]]' THEN
        RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'invalid Google subject';
    END IF;

    -- Match pkg/people.signInKey and lock in the same order as its writes.
    binding_key := encode(sha256(convert_to('https://accounts.google.com', 'UTF8')
                       || decode('00', 'hex') || convert_to(google_subject, 'UTF8')), 'hex');
    SELECT convert_from(value, 'UTF8')::jsonb INTO binding
      FROM public.humagen_state
     WHERE namespace = 'person_signins' AND tenant = assigned_tenant AND key = binding_key
       FOR UPDATE;
    IF NOT FOUND THEN
        RETURN;
    END IF;

    legacy := jsonb_typeof(binding) = 'string';
    person_id := CASE WHEN legacy THEN binding #>> '{}' ELSE binding ->> 'id' END;
    IF person_id IS NULL OR person_id COLLATE "C" !~ '^person:[A-Z2-7]{26,64}$' THEN
        RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'invalid stored sign-in';
    END IF;

    SELECT value INTO lifecycle FROM public.humagen_state
     WHERE namespace = 'person_signins' AND tenant = assigned_tenant AND key = person_id
       FOR UPDATE;
    IF NOT FOUND AND legacy THEN
        INSERT INTO public.humagen_state (namespace, tenant, key, value)
        VALUES ('person_signins', assigned_tenant, person_id, disabled);
    ELSIF lifecycle = convert_to('"active"', 'UTF8') THEN
        UPDATE public.humagen_state SET value = disabled, version = version + 1, updated_at = now()
         WHERE namespace = 'person_signins' AND tenant = assigned_tenant AND key = person_id;
    ELSIF lifecycle IS DISTINCT FROM disabled THEN
        RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'invalid stored sign-in lifecycle';
    END IF;
    IF legacy THEN
        UPDATE public.humagen_state
           SET value = convert_to(jsonb_build_object('id', person_id)::text, 'UTF8'),
               version = version + 1, updated_at = now()
         WHERE namespace = 'person_signins' AND tenant = assigned_tenant AND key = binding_key;
    END IF;

    -- Match pkg/people.disabledMarker. The leader handles provider revocation.
    INSERT INTO public.humagen_state (namespace, tenant, key, value)
    VALUES ('person_signins', '',
            'disabled/' || encode(sha256(convert_to(assigned_tenant, 'UTF8')
                         || decode('00', 'hex') || convert_to(person_id, 'UTF8')), 'hex'),
            convert_to(jsonb_build_object('Tenant', assigned_tenant, 'Person', person_id)::text, 'UTF8'))
    ON CONFLICT (namespace, tenant, key) DO NOTHING;
EXCEPTION
    WHEN insufficient_privilege THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'directory login is not restricted to this tenant';
    WHEN OTHERS THEN
        -- PostgreSQL errors can include stored values, so return a fixed error.
        RAISE EXCEPTION USING ERRCODE = SQLSTATE, MESSAGE = 'could not persist Google sign-in disablement';
END;
$function$;

REVOKE ALL ON FUNCTION humagen_directory.disable_google_signin(text, text) FROM PUBLIC;
COMMIT;
