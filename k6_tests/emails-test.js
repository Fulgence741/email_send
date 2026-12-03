
import http from 'k6/http';
import { check, sleep } from 'k6';
import { Counter } from 'k6/metrics';
import { BASE_URL, HEADERS } from './config.js';

// Compteur des réponses HTTP 200
const successfulRequests = new Counter('successful_requests');

// Configuration du test
export const options = {
    vus: 4,
    duration: '10s',

    thresholds: {
        http_req_failed: ['rate<0.01'],
        http_req_duration: ['p(95)<1000'],
        checks: ['rate>0.99'],
    },
};

export default function () {

    const url = `${BASE_URL}/v1/emails/liste`;

    const payload = JSON.stringify({});

    const params = {
        headers: {
            ...HEADERS,
            'Content-Type': 'application/json',
            'Accept': 'application/json',
        },
        tags: {
            endpoint: 'emails_liste',
        },
        timeout: '30s',
    };

    const response = http.post(url, payload, params);

    // Vérification de la réponse
    const success = check(response, {
        'Status HTTP 200': (r) => r.status === 200,
        'Réponse JSON reçue': (r) => {
            try {
                JSON.parse(r.body);
                return true;
            } catch (e) {
                return false;
            }
        },
    });

    if (response.status === 200) {
        successfulRequests.add(1);
    }

    // Afficher les erreurs uniquement
    if (response.status !== 200) {
        console.error(`ERREUR HTTP: ${response.status}`);
        console.error(`REPONSE: ${response.body}`);
    }

    sleep(1);
}
