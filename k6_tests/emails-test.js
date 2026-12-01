import http from 'k6/http';
import { check, sleep } from 'k6';
import { BASE_URL, HEADERS } from './config.js';

export const options = {
    vus: 2,
    duration: '10s',
};

export default function () {

    const response = http.post(
        `${BASE_URL}/v1/emails/liste`,
        JSON.stringify({}),
        {
            headers: HEADERS,
        }
    );

    console.log(`STATUS: ${response.status}`);
    console.log(`BODY: ${response.body}`);

    check(response, {
        'Status HTTP 200': (r) => r.status === 200,
    });

    sleep(1);
}
