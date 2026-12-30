-- name: ActiveAuthorityGrant :one
SELECT * FROM public.authority_grants
WHERE id = $1 AND grantee_actor = $2 AND employer_cnpj = $3 AND scope = $4 AND status = 'active';

-- name: HoldQueuedFilings :many
UPDATE public.esocial_filings SET status = 'held_revoked', version = version + 1
WHERE grant_id = $1 AND status = 'queued'
RETURNING *;

-- name: CertificateByCase :one
SELECT * FROM public.aso_certificates WHERE case_id = $1 ORDER BY signed_at DESC, id DESC LIMIT 1;

-- name: CaseEvidence :many
SELECT * FROM public.case_evidence_events WHERE case_id = $1 ORDER BY occurred_at, id;
