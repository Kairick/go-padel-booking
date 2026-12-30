# Official AWS Emulator, built from the Linux package (AWS publishes no prebuilt image).
# Source: https://docs.aws.amazon.com/emulator/latest/userguide/getting-started-docker.html
# uname -m picks the package: aarch64 on Apple Silicon, x86_64 on Intel and AMD.
FROM public.ecr.aws/amazonlinux/amazonlinux:2023-minimal
RUN curl -fsSLo /tmp/aws-emulator.rpm "https://downloads.aws.com/aws-emulator/packages/aws-emulator/LTS/latest/aws-emulator-$(uname -m).rpm" \
    && rpm -i /tmp/aws-emulator.rpm && rm /tmp/aws-emulator.rpm \
    && mkdir -p /home/emulator && chown 1000 /home/emulator
USER 1000
ENV HOME=/home/emulator EMULATOR_BIND_ADDRESS=0.0.0.0
ENTRYPOINT ["aws-emulator"]
