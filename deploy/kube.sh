#!/bin/sh
set -eu
cd /tmp
umask 077
openssl req -x509 -nodes -newkey rsa:2048 -days 30 -keyout tls.key -out tls.crt -subj /CN=kube -addext "subjectAltName=DNS:kube,IP:127.0.0.1" 2>/dev/null
admin=$(openssl rand -hex 32)
reader=$(openssl rand -hex 32)
echo "$admin,labadmin,1,system:masters" > tokens
echo "$reader,dartex,2,lab" >> tokens
etcd --data-dir /tmp/store --log-level error &
kube-apiserver --etcd-servers=http://127.0.0.1:2379 --secure-port=6443 \
  --authorization-mode=RBAC --token-auth-file=/tmp/tokens --anonymous-auth=false \
  --tls-cert-file=/tmp/tls.crt --tls-private-key-file=/tmp/tls.key \
  --service-account-issuer=https://kube --service-account-signing-key-file=/tmp/tls.key \
  --service-account-key-file=/tmp/tls.crt --service-cluster-ip-range=10.20.0.0/16 &
pid=$!
k() { kubectl --server=https://127.0.0.1:6443 --certificate-authority=tls.crt --token="$admin" "$@"; }
for i in $(seq 1 60); do
  if k get --raw=/readyz >/dev/null 2>&1; then break; fi
  sleep 1
done
k create role inventory --verb=get,list --resource=deployments.apps,services,serviceaccounts,rolebindings.rbac.authorization.k8s.io,cronjobs.batch
k create rolebinding inventory --role=inventory --user=dartex
k create serviceaccount reports
k create deployment reports --image=localhost/dartex-sample:beta
k set serviceaccount deployment/reports reports
k expose deployment reports --port=8080
k create -f - <<'YAML'
apiVersion: batch/v1
kind: CronJob
metadata:
  name: reports-refresh
spec:
  schedule: "0 5 * * *"
  suspend: true
  jobTemplate:
    spec:
      template:
        spec:
          serviceAccountName: reports
          restartPolicy: Never
          containers:
            - name: reports
              image: localhost/dartex-sample:beta
YAML
cp tls.crt /keys/ca
echo "$reader" > /keys/token
touch /tmp/ready
wait "$pid"
