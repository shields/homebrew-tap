# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Freshl < Formula
  desc "Modern ls replacement with git awareness"
  homepage "https://msrl.dev/freshl"
  url "https://github.com/shields/freshl/archive/refs/tags/v0.20261214.1.tar.gz"
  sha256 "4e61e0f613d513124f27532d739f1a063ffb5bdf2184b3968bc66d24621a33c9"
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
