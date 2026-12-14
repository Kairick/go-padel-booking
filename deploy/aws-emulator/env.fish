# Point AWS CLI/SDKs at the local AWS Emulator. Use ONLY in a separate shell:
#   fish -C 'source deploy/aws-emulator/env.fish'
# Never source it in your main shell: real-AWS commands would silently go to the emulator, or the reverse.
set -l dir ~/.aws/emulator/9297
set -gx AWS_ENDPOINT_URL https://127.0.0.1:9297
set -gx AWS_SHARED_CREDENTIALS_FILE $dir/emulator_credentials
set -gx AWS_CONFIG_FILE $dir/config
set -gx AWS_CA_BUNDLE $dir/ca.pem
set -gx AWS_EC2_METADATA_DISABLED true
set -gx AWS_DISABLE_HOST_PREFIX_INJECTION true
set -gx AWS_REGION us-east-1
set -gx AWS_DEFAULT_REGION us-east-1
set -e AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY AWS_SESSION_TOKEN AWS_PROFILE
set -gx AWS_EMULATOR 1
