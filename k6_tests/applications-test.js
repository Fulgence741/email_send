import http from 'k6/http';
import { check, sleep } from 'k6';
import { BASE_URL, HEADERS } from './config.js';

export const options = {

    stages: [
        { duration: '30s', target: 5 },
        { duration: '1m', target: 20 },
        { duration: '30s', target: 0 },
    ],

    thresholds: {
        http_req_duration: ['p(95)<500'],
        http_req_failed: ['rate<0.01'],
    },
};

export default function () {

    const payload = JSON.stringify({});

    const response = http.post(
        `${BASE_URL}/v1/applications/liste`,
        payload,
        {
            headers: HEADERS,
        }
    );

    check(response, {
        'Statut HTTP 200': (r) => r.status === 200,
        'Temps inférieur à 500ms': (r) => r.timings.duration < 500,
    });

    sleep(1);
}
