resource "aws_codebuild_project" "build_project" {
  name = "my-build-project"

  environment {
    compute_type = "BUILD_GENERAL1_MEDIUM"
    image        = "aws/codebuild/amazonlinux2-x86_64-standard:3.0"
    type         = "LINUX_CONTAINER"
  }
}

resource "aws_codebuild_project" "arm_build_project" {
  name = "my-arm-build-project"

  environment {
    compute_type = "BUILD_GENERAL1_MEDIUM"
    image        = "aws/codebuild/amazonlinux-aarch64-standard:4.0"
    type         = "ARM_CONTAINER"
  }
}
