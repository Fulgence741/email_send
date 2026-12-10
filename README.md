# Email Send API

## Organisation

- `main.go` est le point d'entrée de l'application.
- `src/Setting` centralise la configuration.
- `src/database/database.go` regroupe la connexion GORM, les modèles et les DTO.
- `src/Email` contient les routes, les handlers et l'envoi SMTP.
- `migrations` contient le schéma de la base de données.
- `.env` contient la configuration locale et son modèle.

## Routes

- `POST /v1/applications` 
permet à une application de s'inscrire sans clé API. Corps JSON : 
`{"nom":"mon-application"}`. La clé `api_key` 
de la réponse n'est affichée qu'à la création ; conservez-la pour l'authentification.
- `POST /v1/applications/liste` retourne uniquement l'application correspondant à la clé API.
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
- `POST /v1/emails/liste`
 consulte uniquement les emails de l'application identifiée par `X-API-Key`.
  Chaque email inclut son statut d'envoi (`SENDING`, `SENT` ou `FAILED`).
- `GET /v1/emails/tentatives`
 retourne toutes les tentatives des emails de l'application identifiée par `X-API-Key`. 
 Chaque tentative indique son `id_email` ; aucune identité d'email n'est à fournir dans la requête.

Toutes les routes de consultation et d'envoi nécessitent la clé API de l'application. Les emails sont toujours associés à l'application authentifiée ; le client ne peut pas choisir une autre application. Il n'y a pas de route de suppression ni de route d'administration.

`migrations/000001_initial_schema.up.sql` est le schéma de référence sans rôles ; il inclut les applications, emails, pièces jointes et tentatives.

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

Consulter toutes les tentatives de l'application :

```sh
curl http://localhost:8080/v1/emails/tentatives \
  -H "X-API-Key: votre-cle-api"
```



