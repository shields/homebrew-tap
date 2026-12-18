# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Freshl < Formula
  desc "Modern ls replacement with git awareness"
  homepage "https://msrl.dev/freshl"
  url "https://github.com/shields/freshl/archive/refs/tags/v0.20261218.1.tar.gz"
  sha256 "4958e28d70c35340f92f909bc62908f5292e6bcc088f2b4841acc1e0e564dbdc"
  license "Apache-2.0"

  depends_on "rust" => :build

  def install
    ENV["FRESHL_BUILD_VERSION"] = "#{version} (20f64081691a84cbfa87cab1df50e18dffc44621)"
    system "cargo", "install", *std_cargo_args
  end

  test do
    assert_equal "#{version} (20f64081691a84cbfa87cab1df50e18dffc44621)", shell_output("#{bin}/freshl --version").strip

    system "git", "init", "--quiet"
    (testpath/"a.txt").write "hello"
    assert_match(/\?\s+a\.txt/, shell_output(bin/"freshl"))
  end
end
