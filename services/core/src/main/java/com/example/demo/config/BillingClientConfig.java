package com.example.demo.config;

import com.example.demo.billingclient.BillingClient;
import com.example.demo.billingclient.BillingClientProperties;
import com.example.demo.billingclient.HttpBillingClient;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.http.client.SimpleClientHttpRequestFactory;
import org.springframework.web.client.RestClient;

/**
 * Cấu hình {@link BillingClient} cho Billing service internal API.
 *
 * <p>Bean được tạo vô điều kiện (chưa có feature flag trong giai đoạn này) và
 * hiện chưa được service/controller nào inject. Timeout đặt trên
 * {@link SimpleClientHttpRequestFactory} để áp dụng cho cả connect và read.</p>
 */
@Configuration
@EnableConfigurationProperties(BillingClientProperties.class)
public class BillingClientConfig {

    @Bean
    public BillingClient billingClient(RestClient.Builder restClientBuilder,
                                       BillingClientProperties properties) {
        SimpleClientHttpRequestFactory requestFactory = new SimpleClientHttpRequestFactory();
        requestFactory.setConnectTimeout(properties.connectTimeout());
        requestFactory.setReadTimeout(properties.readTimeout());

        return new HttpBillingClient(restClientBuilder.requestFactory(requestFactory), properties);
    }
}
