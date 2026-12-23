# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Ghist < Formula
  desc "Opinionated git log replacement with a Unicode graph"
  homepage "https://msrl.dev/ghist"
  url "https://github.com/shields/ghist/archive/refs/tags/v0.20261223.5.tar.gz"
  sha256 "ba9fde8bd31d72f3d1f1109846f3d8fbdd6d4667a82efebef953d174507de4d2"
  license "Apache-2.0"

  bottle do
    root_url "https://github.com/shields/homebrew-tap/releases/download/ghist-0.20261223.5"
    sha256 cellar: :any_skip_relocation, arm64_sequoia: "040dc4cd4a30237c1ce01b7797235adc42a046d673086faade58e005d973f9a0"
    sha256 cellar: :any,                 arm64_linux:   "84901b6aa7e3f272845f164fbeeac1c4c256f1aad429bf434b3e10e2fc9975b4"
    sha256 cellar: :any,                 x86_64_linux:  "6cbfe887549313f55033ed47d030e3bdd4a34cec610e53cc99eed50073e79f72"
  end

  depends_on "rust" => :build
  uses_from_macos "git"

  def install
    ENV["GHIST_BUILD_VERSION"] = "#{version} (f902ef1a09dc96469f260a887b93864bcbb3b247)"
    system "cargo", "install", *std_cargo_args
    generate_completions_from_executable(bin/"ghist", "--completions", shells: [:bash, :zsh])
  end

  test do
    assert_equal "#{version} (f902ef1a09dc96469f260a887b93864bcbb3b247)", shell_output("#{bin}/ghist --version").strip
    assert_match "#compdef ghist", (zsh_completion/"_ghist").read
    assert_match "ghist", (bash_completion/"ghist").read

    ENV["GIT_AUTHOR_NAME"] = ENV["GIT_COMMITTER_NAME"] = "Test Author"
    ENV["GIT_AUTHOR_EMAIL"] = ENV["GIT_COMMITTER_EMAIL"] = "test@example.com"
    ENV["GIT_AUTHOR_DATE"] = ENV["GIT_COMMITTER_DATE"] = "2026-01-02T03:04:05+0000"
    system "git", "init", "--initial-branch=main"
    (testpath/"a.txt").write "hello\n"
    system "git", "add", "a.txt"
    system "git", "commit", "--message=first commit"

    log = shell_output("#{bin}/ghist --stat")
    assert_match "(HEAD -> main)", log
    assert_match(/Author:\s+Test Author <test@example\.com>/, log)
    assert_match(/AuthorDate:\s+2026-01-02 03:04:05 \+0000/, log)
    assert_match "first commit", log
    assert_match "a.txt", log
  end
end
