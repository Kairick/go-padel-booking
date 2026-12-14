# Official AWS Emulator, built from the Linux package (AWS publishes no prebuilt image).
# Source: https://docs.aws.amazon.com/emulator/latest/userguide/getting-started-docker.html
# Apple Silicon: aarch64 package. On x86_64 hosts use aws-emulator-x86_64.rpm.
FROM public.ecr.aws/amazonlinux/amazonlinux:2023-minimal
ADD https://downloads.aws.com/aws-emulator/packages/aws-emulator/LTS/latest/aws-emulator-aarch64.rpm /tmp/aws-emulator.rpm
RUN rpm -i /tmp/aws-emulator.rpm && rm /tmp/aws-emulator.rpm \
    && mkdir -p /home/emulator && chown 1000 /home/emulator
USER 1000
ENV HOME=/home/emulator EMULATOR_BIND_ADDRESS=0.0.0.0
ENTRYPOINT ["aws-emulator"]
