-- ============================================ -- MIGRATION 000001 : ROLLBACK -- ============================================

-- ============================================ -- SUPPRESSION DES INDEX -- ============================================

DROP INDEX IF EXISTS idx_tentatives_envoi_date; DROP INDEX IF EXISTS idx_tentatives_envoi_statut; DROP INDEX IF EXISTS idx_tentatives_envoi_id_email;

DROP INDEX IF EXISTS idx_pieces_jointes_id_email;

DROP INDEX IF EXISTS idx_emails_date_prochaine_tentative; DROP INDEX IF EXISTS idx_emails_date_creation; DROP INDEX IF EXISTS idx_emails_statut; DROP INDEX IF EXISTS idx_emails_id_application;

DROP INDEX IF EXISTS idx_applications_id_role;

-- ============================================ -- SUPPRESSION DES TABLES -- ============================================

DROP TABLE IF EXISTS tentatives_envoi;

DROP TABLE IF EXISTS pieces_jointes;

DROP TABLE IF EXISTS emails;

DROP TABLE IF EXISTS applications;

DROP TABLE IF EXISTS roles;

-- ============================================ -- FIN ROLLBACK 000001 -- ============================================