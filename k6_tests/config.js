export const BASE_URL = __ENV.API_BASE_URL || 'http://localhost:8080';

export const HEADERS = {
    'Content-Type': 'application/json',
    'x-api-key': __ENV.API_KEY || '',
};