# Email Send API

## Organisation

- `main.go` est le point d'entrée de l'application.
- `src/Setting` centralise la configuration.
- `src/database/database.go` regroupe la connexion GORM, les modèles et les DTO.
- `src/Email` contient les routes, les handlers et l'envoi SMTP.
- `migrations` contient le schéma de la base de données.
- `.env` contient la configuration locale et son modèle.

## Routes

- Configurez `ADMIN_API_KEY` avec une clé secrète aléatoire d'au moins 32 caractères. Cette clé admin ne doit pas être partagée avec les applications. Elle s'envoie dans l'en-tête `X-API-Key`.
- `POST /v1/applications` permet à une application de s'inscrire sans clé API. Corps JSON : `{"nom":"mon-application"}`. Le rôle `USER` et ses permissions sont attribués automatiquement. La clé `api_key` de la réponse n'est affichée qu'à la création ; conservez-la pour l'authentification.
- `POST /v1/applications/liste` retourne l'application de la clé applicative, ou toutes les applications pour l'admin.
- `PUT /v1/applications/{id}` modifie le rôle (admin uniquement), corps JSON : `{"role":"MODERATOR"}`. Les rôles applicatifs disponibles sont `USER` et `MODERATOR` (`ADMIN` est réservé à la clé admin) ; les permissions sont automatiquement recalculées selon le rôle.
- `POST /v1/applications/supprimer/{id}` supprime une application et ses emails, tentatives et pièces jointes (admin uniquement). Une application ne peut pas se supprimer elle-même.
- `POST /v1/emails` envoie un email et enregistre son résultat dans `emails` et
  `tentatives_envoi`. La clé API identifie l'application ; à mettre dans
  l'en-tête `X-API-Key`. Sans pièce jointe, envoyez les champs
  `destinataire`, `objet`, `message` et `type_contenu` (`TEXT` ou `HTML`) en
  JSON ou en formulaire. Avec des pièces jointes, utilisez
  `multipart/form-data` et ajoutez un ou plusieurs champs `fichiers`. Jusqu'à
  5 fichiers PDF, GIF, PNG, JPEG, XLS ou XLSX sont acceptés, de 10 Mio chacun
  et 25 Mio au total. Le contenu doit correspondre à l'extension ; les fichiers
  XLSX sont vérifiés comme classeurs Office Open XML. En cas d'échec SMTP,
  l'envoi est réessayé jusqu'à deux fois au total, avec un délai de 5 secondes
  entre les tentatives.
- `POST /v1/emails/liste` consulte les emails de l'application identifiée par la clé `X-API-Key`. L'admin peut consulter ceux de toutes les applications.
- `POST /v1/emails/supprimer/{id}` supprime un email appartenant à l'application identifiée par la clé `X-API-Key`. L'admin peut supprimer tout email.
- `POST /v1/tentatives` retourne directement la liste détaillée des tentatives
  d'envoi de l'application identifiée par la clé `X-API-Key` ; l'admin peut toutes les consulter.

Une application `USER` peut créer, consulter et supprimer ses propres emails, ainsi que consulter ses tentatives. Une application `MODERATOR` peut uniquement consulter ses propres emails et tentatives ; elle ne peut ni créer ni supprimer d'email. Un changement de rôle par l'admin remplace automatiquement les permissions. Une permission manquante renvoie `403`, une clé absente ou invalide `401`, et les entrées invalides `400`. L'admin contourne les permissions applicatives mais reste authentifié et limité comme les autres clients.

Pour créer un email en tant qu'admin, fournissez aussi `id_application` dans le JSON ou le formulaire multipart ; une application ne peut pas choisir cette valeur pour agir au nom d'une autre. La suppression d'un email supprime également ses pièces jointes et ses tentatives d'envoi.

Sur une base neuve, appliquez les migrations dans l'ordre : `migrations/000001_initial_schema.up.sql`, puis `migrations/000002_application_permissions.up.sql`. Si la première migration est déjà appliquée, appliquez uniquement la deuxième ; elle ajoute les permissions propres à chaque application.

Les routes `/v1` sont limitées à 60 requêtes par minute et par adresse IP.
Les routes protégées ont également une limite de 60 requêtes par minute et par
application. Les compteurs sont partagés via Redis.

Exemple avec `Postman` :

Email sans pièce jointe :

```sh
curl -X POST http://localhost:8080/v1/emails \
  -H "X-API-Key: votre-cle-api" \
  -H "Content-Type: application/json" \
  -d '{"destinataire":"destinataire@mail.com","objet":"Bonjour","message":"Contenu du message","type_contenu":"TEXT"}'
```

Email avec pièces jointes :

```sh
curl -X POST http://localhost:8080/v1/emails \
  -H "X-API-Key: votre-cle-api" \
  -F "destinataire=destinataire@mail.com" \
  -F "objet=Bonjour" \
  -F "message=Contenu du message" \
  -F "type_contenu=TEXT" \
  -F "fichiers=@./document.pdf" \
  -F "fichiers=@./image.png"
```




