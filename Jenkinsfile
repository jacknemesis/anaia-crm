// Despliegue continuo de Anaia en la VM anaia-crm (LookerHost).
// Jenkins corre en la misma VM (red del host, Docker del host) y revisa GitHub
// cada 2 minutos: cada commit en main se prueba, se construye y se despliega.
// Los secretos viven solo en el servidor (/opt/anaia/.env), nunca en el repo.
pipeline {
  agent any
  options {
    disableConcurrentBuilds()
    buildDiscarder(logRotator(numToKeepStr: '20'))
    timeout(time: 30, unit: 'MINUTES')
  }
  triggers { pollSCM('H/2 * * * *') }
  environment {
    COMPOSE = 'docker compose -f deploy/docker-compose.yml --env-file /opt/anaia/.env'
  }
  stages {
    stage('Pruebas') {
      steps {
        sh 'docker build --target test -f deploy/Dockerfile -t anaia-crm:test .'
        sh 'docker build --target test -t anaia-whatsapp:test whatsapp'
      }
    }
    stage('Imagen') {
      steps {
        sh '$COMPOSE build app whatsapp'
      }
    }
    stage('Desplegar') {
      steps {
        sh '''
          $COMPOSE up -d --remove-orphans
          PORT=$(grep '^ANAIA_PORT=' /opt/anaia/.env | cut -d= -f2)
          for i in $(seq 1 45); do
            if curl -fsS "http://127.0.0.1:${PORT:-8080}/healthz"; then echo; echo "Desplegado"; exit 0; fi
            sleep 2
          done
          $COMPOSE logs --tail 80 app
          exit 1
        '''
      }
    }
  }
  post {
    always { sh 'docker image prune -f >/dev/null || true' }
  }
}
