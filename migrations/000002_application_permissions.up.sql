CREATE TABLE application_permissions (
    id_application BIGINT NOT NULL,
    permission VARCHAR(50) NOT NULL,

    CONSTRAINT pk_application_permissions
        PRIMARY KEY (id_application, permission),
    CONSTRAINT fk_application_permissions_applications
        FOREIGN KEY (id_application)
        REFERENCES applications(id_application)
        ON UPDATE RESTRICT
        ON DELETE CASCADE,
    CONSTRAINT chk_application_permissions_permission
        CHECK (permission IN (
            'email:create',
            'email:read',
            'email:delete',
            'attempts:read'
        ))
);

INSERT INTO application_permissions (id_application, permission)
SELECT applications.id_application, role_permissions.permission
FROM applications
JOIN roles ON roles.id_role = applications.id_role
CROSS JOIN (
        VALUES
            ('email:create'),
            ('email:read'),
            ('email:delete'),
            ('attempts:read')
) AS role_permissions(permission)
WHERE (roles.nom_role = 'USER')
   OR (
           roles.nom_role = 'MODERATOR'
           AND role_permissions.permission IN ('email:read', 'attempts:read')
   );
