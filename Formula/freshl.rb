# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Freshl < Formula
  desc "Modern ls replacement with git awareness"
  homepage "https://msrl.dev/freshl"
  url "https://github.com/shields/freshl/archive/refs/tags/v0.20261230.1.tar.gz"
  sha256 "b7bbf110ff8267d6287cfd5e4ac0116a79b39b54d1fdb8581be4f9e59d4c65b4"
  license "Apache-2.0"

  bottle do
    root_url "https://github.com/shields/homebrew-tap/releases/download/freshl-0.20261230.1"
    sha256 cellar: :any_skip_relocation, arm64_sequoia: "ebf6c09d8f252a0b76a4e8d9da90d5fdb216e84b789409f0740fc8dc4ce44324"
    sha256 cellar: :any,                 arm64_linux:   "20390889f801c4353c6f6027375e76ca1754b836931df46bfe1ca89668d0d38d"
    sha256 cellar: :any,                 x86_64_linux:  "638b2706143ddbe793e37707dd9d3cc9d51f75796f08bf25e3ec34ad70eb9308"
  end

  depends_on "rust" => :build

  def install
    ENV["FRESHL_BUILD_VERSION"] = "#{version} (4d9431193ae5f0a69f904e9f41c06776a3e43cc1)"
    system "cargo", "install", *std_cargo_args
  end

  test do
    assert_equal "#{version} (4d9431193ae5f0a69f904e9f41c06776a3e43cc1)", shell_output("#{bin}/freshl --version").strip

    system "git", "init", "--quiet"
    (testpath/"a.txt").write "hello"
    assert_match(/\?\s+a\.txt/, shell_output(bin/"freshl"))
  end
end
