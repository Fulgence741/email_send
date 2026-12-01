export const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';

export const API_KEY = __ENV.API_KEY || '';

export const HEADERS = {
    'Content-Type': 'application/json',
    'X-API-Key': API_KEY,
};
