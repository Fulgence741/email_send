<?php
    declare(strict_types=1);
    error_reporting(E_ALL ^ E_DEPRECATED);
        setlocale(LC_TIME, "fr_FR");
    require_once __DIR__ . '/vendor/autoload.php';
    use Psr\Http\Message\ResponseInterface;
    use Psr\Http\Message\ServerRequestInterface;
    use Psr\Http\Server\RequestHandlerInterface;
    use Slim\Factory\AppFactory;
    require_once __DIR__ . '/src/Setting/ApiCache.php';
    require_once __DIR__ . '/src/Setting/ApiException.php';
    require_once __DIR__ . '/src/Setting/AuthMiddleware.php';
    require_once __DIR__ . '/src/Setting/Database.php';
    require_once __DIR__ . '/src/Setting/EventBus.php';
    require_once __DIR__ . '/src/Setting/JWT.php';
    require_once __DIR__ . '/src/Setting/Response.php';
    require_once __DIR__ . '/src/Setting/Validator.php';
    require_once __DIR__ . '/src/Setting/RateLimiter.php';
    
    require_once __DIR__ . '/src/Redis/RedisClient.php';

    require_once __DIR__ . '/src/Auth.php';
    
    require_once __DIR__ . '/src/CollectionTask.php';
    require_once __DIR__ . '/src/FieldDiscovery.php';
    require_once __DIR__ . '/src/Fournisseur.php';
    require_once __DIR__ . '/src/Opportunity.php';
    require_once __DIR__ . '/src/OpportunityRequest.php';   
    require_once __DIR__ . '/src/Organization.php';
    require_once __DIR__ . '/src/OrganizationMember.php';
    require_once __DIR__ . '/src/Permission.php';
    require_once __DIR__ . '/src/Project.php';
    require_once __DIR__ . '/src/ProjectMember.php';
    require_once __DIR__ . '/src/Report.php';
    require_once __DIR__ . '/src/Resource.php';
    
    require_once __DIR__ . '/src/Biomasse/BiomassSource.php';
    require_once __DIR__ . '/src/Biomasse/BiomassDeposit.php';
    require_once __DIR__ . '/src/Biomasse/BiomassMeasurement.php';
    require_once __DIR__ . '/src/Biomasse/BiomassVerification.php';
    require_once __DIR__ . '/src/Biomasse/BiomassEvidence.php';
    require_once __DIR__ . '/src/Biomasse/BiomassConsolidation.php';
    require_once __DIR__ . '/src/Biomasse/BiomassAvailability.php';
    require_once __DIR__ . '/src/Biomasse/BiomassLogistics.php';

    require_once __DIR__ . '/src/Energy/EnergyEngine.php';
    require_once __DIR__ . '/src/Energy/EnergyScenario.php';
    require_once __DIR__ . '/src/Energy/EnergyComparison.php';
    require_once __DIR__ . '/src/Energy/EnergySite.php';
    require_once __DIR__ . '/src/Energy/EnergyEngineEndpoint.php';
    require_once __DIR__ . '/src/Energy/EnergyEconomics.php';
    require_once __DIR__ . '/src/Energy/EnergyEconomicReference.php';
    require_once __DIR__ . '/src/Energy/EnergyDecision.php';
    require_once __DIR__ . '/src/Energy/EnergyReporting.php';
    require_once __DIR__ . '/src/Energy/EnergySizing.php';
    
    $app = AppFactory::create();
    $app->add(new AuthMiddleware());
    $app->addBodyParsingMiddleware();
    
    ini_set('display_errors', '1');
    ini_set('display_startup_errors', '1');
    ini_set('error_log','/storage/logs/errors.log'); 

    $app->post('/v1/{resource}', function (ServerRequestInterface $q, ResponseInterface $r, array $args) {
            $rClaims = $q->getAttribute('claims');
            $rResource = strtolower($args['resource'] ?? '');
            $rBody = $q->getParsedBody();
            if (!is_array($rBody)) $rBody = [];
            $rAction = strtolower(trim((string)($rBody['action'] ?? '')));
            $rRate = RateLimiter::enforce($q, is_array($rClaims) ? $rClaims : null, $rResource, $rAction);
            $rCacheable = $rResource !== 'auth' && in_array($rAction, ['all', 'one'], true);
            $rCacheKey = null;
            if ($rCacheable) {
                $rCacheKey = ApiCache::key($rResource, $rBody, is_array($rClaims) ? $rClaims : null);
                $rCached = ApiCache::get($rCacheKey);
                if ($rCached !== null) {
                    $rCachedResponse = $r->withHeader('Content-Type', 'application/json')
                        ->withHeader('X-Cache', 'HIT')
                        ->withHeader('X-RateLimit-Limit-IP', (string)RateLimiter::ipLimit())
                        ->withHeader('X-RateLimit-Remaining-IP', (string)$rRate['remaining_ip']);
                    if (is_array($rClaims)) {
                        $rCachedResponse = $rCachedResponse
                            ->withHeader('X-RateLimit-Limit-User', (string)RateLimiter::userLimit())
                            ->withHeader('X-RateLimit-Remaining-User', (string)$rRate['remaining_user']);
                    }
                    $rCachedResponse->getBody()->write(json_encode(
                        Response::success($rCached),
                        JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR
                    ));
                    return $rCachedResponse;
                }
            }

            $rBody['_files'] = $_FILES;
            $db = Database::connection();

            if ($rResource === 'auth')   $rs = Auth::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'resources') $rs = Resource::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'fournisseurs') $rs = Fournisseur::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'field-discoveries') $rs = FieldDiscovery::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'collection-tasks') $rs = CollectionTask::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'energy-sites') $rs = EnergySite::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'opportunities') $rs = Opportunity::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'opportunity-requests') $rs = OpportunityRequest::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'organization-members') $rs = OrganizationMember::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'organizations') $rs = Organization::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'permissions') $rs = Permission::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'project-members') $rs = ProjectMember::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'projects') $rs = Project::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'reports') $rs = Report::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'biomass-sources') $rs = BiomassSource::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'biomass-deposits') $rs = BiomassDeposit::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'energy-engine')  $rs = EnergyEngineEndpoint::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'energy-scenarios') $rs = EnergyScenario::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'biomass-measurements') $rs = BiomassMeasurement::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'biomass-verifications') $rs = BiomassVerification::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'biomass-evidence') $rs = BiomassEvidence::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'biomass-consolidation') $rs = BiomassConsolidation::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'biomass-availability') $rs = BiomassAvailability::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'energy-comparisons') $rs = EnergyComparison::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'biomass-logistics') $rs = BiomassLogistics::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'energy-economics') $rs = EnergyEconomics::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'energy-economic-references') $rs = EnergyEconomicReference::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'energy-sizing') $rs = EnergySizing::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'energy-decisions') $rs = EnergyDecision::handle($db, $rBody, $rClaims);
            elseif ($rResource === 'energy-reporting') $rs = EnergyReporting::handle($db, $rBody, $rClaims);
            else throw new ApiException('RESOURCE_NOT_FOUND','Ressource non disponible.',404);
        
            if ($rCacheable && $rCacheKey !== null) {
                ApiCache::set($rCacheKey,$rs, $rAction === 'one' ? ApiCache::oneTtl() : ApiCache::allTtl());
            }

            if (in_array($rAction, ['add', 'mod', 'del', 'observe', 'verify', 'consolidate'], true)) {
                ApiCache::invalidateResource($rResource);
                EventBus::publish($rResource, $rAction, is_array($rClaims) ? $rClaims : null, $rBody);
            }

            $responseData = Response::success($rs);
            $r->getBody()->write(json_encode($responseData,JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES | JSON_PRETTY_PRINT | JSON_THROW_ON_ERROR));

            $response = $r
                ->withHeader('Content-Type', 'application/json')
                ->withHeader('X-Cache', $rCacheable ? 'MISS' : 'BYPASS')
                ->withHeader('X-RateLimit-Limit-IP', (string)RateLimiter::ipLimit())
                ->withHeader('X-RateLimit-Remaining-IP', (string)$rRate['remaining_ip']);

            if (is_array($rClaims)) {
                $response = $response
                    ->withHeader('X-RateLimit-Limit-User', (string)RateLimiter::userLimit())
                    ->withHeader('X-RateLimit-Remaining-User', (string)$rRate['remaining_user']);
            }

            return $response;

    });

    $errorMiddleware = $app->addErrorMiddleware(true, true, true);
    $errorMiddleware->setErrorHandler(
        ApiException::class,
        function ($request, $exception, $displayErrorDetails) use ($app) {

            $rs = $app->getResponseFactory()->createResponse();

            $result = Response::error(
                $exception->getApiCode(),
                $exception->getMessage(),
                $exception->getDetails()
            );

            $rs->getBody()->write(
                json_encode(
                    $result,
                    JSON_UNESCAPED_UNICODE |
                    JSON_UNESCAPED_SLASHES |
                    JSON_THROW_ON_ERROR
                )
            );

            return $rs
                ->withStatus($exception->getStatus())
                ->withHeader('Content-Type', 'application/json');
        }
    );

    $app->add(function ( ServerRequestInterface $q,  RequestHandlerInterface $h): ResponseInterface { // CORS — front SÈVE local
        $origin = $q->getHeaderLine('Origin');
        $allowedOrigins = [
            'http://127.0.0.1:8408',
            'http://localhost:8408',
            'http://127.0.0.1:8409',
            'http://localhost:8409',
        ];

        if ($q->getMethod() === 'OPTIONS')  $r = new \Slim\Psr7\Response(204);
        else $r = $h->handle($q);

        if ($origin !== '' && in_array($origin, $allowedOrigins, true)) {
            $r = $r
                ->withHeader('Access-Control-Allow-Origin', $origin)
                ->withHeader('Vary', 'Origin')
                ->withHeader('Access-Control-Allow-Methods', 'POST, OPTIONS')
                ->withHeader('Access-Control-Allow-Headers', 'Content-Type, Authorization')
                ->withHeader('Access-Control-Max-Age', '86400');
        }

        return $r;
    });

    $app->run();
?>