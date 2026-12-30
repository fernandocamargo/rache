-- +goose Up
SET LOCAL ROLE service_contracts_owner;
CREATE TABLE public.sst_cases (
    tenant text NOT NULL DEFAULT current_setting('app.tenant', true) REFERENCES public.tenants(id),
    id text NOT NULL,
    version bigint NOT NULL DEFAULT 1,
    worker_actor text NOT NULL,
    employer_cnpj text NOT NULL,
    exam_type text NOT NULL,
    status text NOT NULL,
    journey_id text NOT NULL,
    journey_version text NOT NULL,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (tenant, id)
);
SELECT public.tenant_table('public.sst_cases');
ALTER TABLE public.sst_cases FORCE ROW LEVEL SECURITY;
CREATE TABLE public.authority_grants (
    tenant text NOT NULL DEFAULT current_setting('app.tenant', true) REFERENCES public.tenants(id),
    id text NOT NULL,
    version bigint NOT NULL DEFAULT 1,
    employer_cnpj text NOT NULL,
    grantee_actor text NOT NULL,
    scope text NOT NULL,
    status text NOT NULL,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (tenant, id)
);
SELECT public.tenant_table('public.authority_grants');
ALTER TABLE public.authority_grants FORCE ROW LEVEL SECURITY;
CREATE TABLE public.aso_certificates (
    tenant text NOT NULL DEFAULT current_setting('app.tenant', true) REFERENCES public.tenants(id),
    id text NOT NULL,
    version bigint NOT NULL DEFAULT 1,
    case_id text NOT NULL,
    worker_actor text NOT NULL,
    fit_for_duty boolean NOT NULL,
    clinical_notes text NOT NULL,
    signed_by_crm text NOT NULL,
    signed_at timestamptz NOT NULL,
    PRIMARY KEY (tenant, id),
    FOREIGN KEY (tenant, case_id) REFERENCES public.sst_cases(tenant, id)
);
CREATE INDEX aso_certificates_case_idx ON public.aso_certificates (tenant, case_id);
SELECT public.tenant_table('public.aso_certificates');
ALTER TABLE public.aso_certificates FORCE ROW LEVEL SECURITY;
CREATE TABLE public.esocial_filings (
    tenant text NOT NULL DEFAULT current_setting('app.tenant', true) REFERENCES public.tenants(id),
    id text NOT NULL,
    version bigint NOT NULL DEFAULT 1,
    case_id text NOT NULL,
    grant_id text NOT NULL,
    event_code text NOT NULL,
    status text NOT NULL,
    protocol_ref text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    PRIMARY KEY (tenant, id),
    FOREIGN KEY (tenant, case_id) REFERENCES public.sst_cases(tenant, id),
    FOREIGN KEY (tenant, grant_id) REFERENCES public.authority_grants(tenant, id)
);
CREATE INDEX esocial_filings_case_idx ON public.esocial_filings (tenant, case_id);
CREATE INDEX esocial_filings_grant_idx ON public.esocial_filings (tenant, grant_id);
SELECT public.tenant_table('public.esocial_filings');
ALTER TABLE public.esocial_filings FORCE ROW LEVEL SECURITY;
CREATE TABLE public.case_evidence_events (
    tenant text NOT NULL DEFAULT current_setting('app.tenant', true) REFERENCES public.tenants(id),
    id text NOT NULL,
    version bigint NOT NULL DEFAULT 1,
    case_id text NOT NULL,
    event_kind text NOT NULL,
    actor text NOT NULL,
    detail text NOT NULL,
    occurred_at timestamptz NOT NULL,
    PRIMARY KEY (tenant, id),
    FOREIGN KEY (tenant, case_id) REFERENCES public.sst_cases(tenant, id)
);
CREATE INDEX case_evidence_events_case_idx ON public.case_evidence_events (tenant, case_id);
SELECT public.tenant_table('public.case_evidence_events');
REVOKE UPDATE, DELETE ON public.case_evidence_events FROM service_contracts_app;
ALTER TABLE public.case_evidence_events FORCE ROW LEVEL SECURITY;
RESET ROLE;

-- +goose Down
DROP TABLE public.case_evidence_events;
DROP TABLE public.esocial_filings;
DROP TABLE public.aso_certificates;
DROP TABLE public.authority_grants;
DROP TABLE public.sst_cases;
